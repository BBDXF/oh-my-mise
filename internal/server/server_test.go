package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTest(t *testing.T) (*Server, http.Handler) {
	t.Setenv("OMM_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := New(ctx, "127.0.0.1:7788", "tok", "test")
	return s, s.Handler()
}

func do(h http.Handler, method, path, host string, hdr map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if host != "" {
		r.Host = host
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAuthRules(t *testing.T) {
	_, h := newTest(t)
	bearer := map[string]string{"Authorization": "Bearer tok"}
	cases := []struct {
		name, method, path, host string
		hdr                      map[string]string
		want                     int
	}{
		{"health open", "GET", "/api/health", "127.0.0.1:7788", nil, 200},
		{"no token", "GET", "/api/status", "127.0.0.1:7788", nil, 401},
		{"bad token", "GET", "/api/status", "127.0.0.1:7788", map[string]string{"Authorization": "Bearer x"}, 401},
		{"good token", "GET", "/api/status", "127.0.0.1:7788", bearer, 200},
		{"rebinding host", "GET", "/api/health", "evil.example:7788", nil, 403},
		{"post without X-OMM", "POST", "/api/update", "127.0.0.1:7788", bearer, 403},
		{"cross origin", "POST", "/api/update", "127.0.0.1:7788", map[string]string{"Authorization": "Bearer tok", "X-OMM": "1", "Origin": "http://evil.example"}, 403},
		{"static open", "GET", "/", "localhost:7788", nil, 200},
	}
	for _, c := range cases {
		if got := do(h, c.method, c.path, c.host, c.hdr, "{}").Code; got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestLoginCookie(t *testing.T) {
	_, h := newTest(t)
	w := do(h, "GET", "/?token=tok", "127.0.0.1:7788", nil, "")
	if w.Code != 303 || !strings.Contains(w.Header().Get("Set-Cookie"), "omm_token=tok") || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatalf("login: %d %v", w.Code, w.Header())
	}
	w = do(h, "GET", "/?token=wrong", "127.0.0.1:7788", nil, "")
	if w.Header().Get("Set-Cookie") != "" {
		t.Fatal("wrong token must not set a cookie")
	}
	if do(h, "GET", "/api/status", "127.0.0.1:7788", map[string]string{"Cookie": "omm_token=tok"}, "").Code != 200 {
		t.Fatal("cookie auth")
	}
}

func TestInstallRefusesUnlistedSpec(t *testing.T) {
	_, h := newTest(t)
	hdr := map[string]string{"Authorization": "Bearer tok", "X-OMM": "1"}
	for _, body := range []string{`{"spec":"--help"}`, `{"spec":"a b"}`, `{"spec":""}`} {
		if c := do(h, "POST", "/api/install", "127.0.0.1:7788", hdr, body).Code; c != 400 {
			t.Errorf("%s: got %d", body, c)
		}
	}
}

func TestJobsRunSeriallyWithLog(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j := NewJobs(ctx)
	a := j.Submit("t", "a", func(_ context.Context, w *logWriter) error {
		w.Write([]byte("one\n"))
		time.Sleep(50 * time.Millisecond)
		return nil
	})
	b := j.Submit("t", "b", func(_ context.Context, w *logWriter) error { return context.DeadlineExceeded })
	for i := 0; i < 100 && j.Snapshot(b).Status != "failed"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if j.Snapshot(a).Status != "done" || j.Snapshot(b).Status != "failed" || j.Snapshot(b).Error == "" {
		t.Fatalf("a=%v b=%v", j.Snapshot(a), j.Snapshot(b))
	}
	if l, done := a.log.readFrom(0); string(l) != "one\n" || !done {
		t.Fatalf("log %q %v", l, done)
	}
}

func TestPutConfigValidates(t *testing.T) {
	_, h := newTest(t)
	hdr := map[string]string{"Authorization": "Bearer tok", "X-OMM": "1"}
	if c := do(h, "PUT", "/api/config", "127.0.0.1:7788", hdr, `{"text":"[net]\nmirrors = true\n"}`).Code; c != 200 {
		t.Fatalf("valid: %d", c)
	}
	if c := do(h, "PUT", "/api/config", "127.0.0.1:7788", hdr, `{"text":"[net]\nbogus = 1\n"}`).Code; c != 400 {
		t.Fatalf("unknown key accepted: %d", c)
	}
}

func TestSSEEndsImmediatelyForFinishedJob(t *testing.T) {
	s, h := newTest(t)
	j := s.Jobs.Submit("t", "x", func(_ context.Context, w *logWriter) error { w.Write([]byte("hi")); return nil })
	for i := 0; i < 100 && s.Jobs.Snapshot(j).Status != "done"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	done := make(chan string, 1)
	go func() {
		done <- do(h, "GET", "/api/jobs/"+j.ID+"/events", "127.0.0.1:7788", map[string]string{"Authorization": "Bearer tok"}, "").Body.String()
	}()
	select {
	case body := <-done:
		if !strings.Contains(body, `"hi"`) || !strings.Contains(body, "event: end") {
			t.Fatalf("body %q", body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("end event delayed")
	}
}

func TestManageEndpointsValidate(t *testing.T) {
	_, h := newTest(t)
	hdr := map[string]string{"Authorization": "Bearer tok", "X-OMM": "1"}
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/api/info?name=--x", "", 400},
		{"POST", "/api/upgrade", `{"specs":["-g"]}`, 400},
		{"POST", "/api/buckets", `{"action":"add","name":"a/b"}`, 400},
		{"POST", "/api/buckets", `{"action":"add","name":"mine","repo":"bad"}`, 400},
		{"POST", "/api/buckets", `{"action":"rm","name":"nope"}`, 404},
		{"POST", "/api/buckets", `{"action":"zzz","name":"x"}`, 400},
		{"POST", "/api/cache/clean", `{"items":["nope"]}`, 400},
		{"GET", "/api/buckets", "", 200},
		{"POST", "/api/install", `{"spec":"aqua:o/r","local":true,"dir":"relative"}`, 400},
		{"POST", "/api/uninstall", `{"specs":["ripgrep"],"local":true,"dir":"relative"}`, 400},
	}
	for _, c := range cases {
		if got := do(h, c.method, c.path, "127.0.0.1:7788", hdr, c.body).Code; got != c.want {
			t.Errorf("%s %s %s: got %d want %d", c.method, c.path, c.body, got, c.want)
		}
	}
}

func TestProjectDir(t *testing.T) {
	dir := t.TempDir()
	if got, err := projectDir(dir); err != nil || got != filepath.Clean(dir) {
		t.Fatalf("valid dir: got %q err %v", got, err)
	}
	if got, err := projectDir(""); err != nil || got != "" {
		t.Fatalf("empty dir: got %q err %v", got, err)
	}
	if _, err := projectDir("relative/path"); err == nil {
		t.Fatal("relative directory must be rejected")
	}
	if _, err := projectDir(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing directory must be rejected")
	}
	f := filepath.Join(dir, "file")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := projectDir(f); err == nil {
		t.Fatal("file must be rejected")
	}
}
