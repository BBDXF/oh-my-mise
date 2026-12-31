package source

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeBucketZip(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

func TestScoopUpdateIndexSearch(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	zips := map[string][]byte{
		"/ScoopInstaller/Main/archive/HEAD.zip": fakeBucketZip(t, map[string]string{
			"Main-master/bucket/ripgrep.json": "\ufeff" + `{"version":"16.0.0","description":"fast grep","homepage":"https://x"}`,
			"Main-master/bucket/sub/jq.json":  `{"version":"1.8.2","description":"json processor"}`,
			"Main-master/bucket/broken.json":  `{not json`,
			"Main-master/scripts/7-zip/a.reg": "REG",
		}),
		"/ScoopInstaller/Extras/archive/HEAD.zip": fakeBucketZip(t, map[string]string{
			"Extras-master/bucket/ripgrep-all.json": `{"version":"0.10.10","description":"ripgrep plus"}`,
		}),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if z, ok := zips[r.URL.Path]; ok {
			w.Write(z)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	rewrite := func(u string) string { return strings.Replace(u, "https://github.com", srv.URL, 1) }

	s := NewScoop([]string{"main", "extras", "nope"}, nil, rewrite)
	if len(s.Buckets) != 2 {
		t.Fatalf("unknown bucket must be ignored: %+v", s.Buckets)
	}
	if err := s.Update(context.Background()); err != nil {
		t.Fatal(err)
	}
	es, _ := s.Entries()
	if len(es) != 3 { // broken.json skipped
		t.Fatalf("entries: %+v", es)
	}
	ps, _ := s.Search(context.Background(), "ripgrep", 10)
	if len(ps) != 2 || ps[0].Name != "ripgrep" || ps[0].Version != "16.0.0" || ps[1].Name != "ripgrep-all" {
		t.Fatalf("search: %+v", ps)
	}
	e := ps[0].Raw.(ScoopEntry)
	if e.Rel != "bucket/ripgrep.json" || e.Repo != "ScoopInstaller/Main" {
		t.Fatalf("entry: %+v", e)
	}
	if p, ok := s.Get("jq"); !ok || p.Raw.(ScoopEntry).Rel != "bucket/sub/jq.json" {
		t.Fatalf("get jq: %+v %v", p, ok)
	}
	// fresh process reads index from disk
	s2 := NewScoop([]string{"main", "extras"}, nil, rewrite)
	if es2, err := s2.Entries(); err != nil || len(es2) != 3 {
		t.Fatalf("reload: %v %d", err, len(es2))
	}
	// a failing refresh keeps the old copy and does not error
	srv.Close()
	if err := s.Update(context.Background()); err != nil {
		t.Fatalf("stale copy should be kept silently: %v", err)
	}
	if es3, _ := s.Entries(); len(es3) != 3 {
		t.Fatalf("index lost after failed refresh: %d", len(es3))
	}
}

func TestManifestFlags(t *testing.T) {
	cases := []struct {
		json string
		want string
	}{
		{`{"url":"https://x/a.zip"}`, ""},
		{`{"url":"https://x/a.7z"}`, "7z"},
		{`{"pre_install":"x","url":"https://x/a.zip"}`, "hooks"},
		{`{"architecture":{"64bit":{"url":"https://x/setup.exe#/dl.7z","post_install":["a"]}}}`, "hooks,7z,nsis-or-sfx"},
		{`{"url":"https://x/a.msi"}`, "msi"},
		{`{"innosetup":true,"url":"https://x/a.exe"}`, "inno"},
		{`{"installer":{"file":"a.exe","args":["/S"]},"url":"https://x/a.exe"}`, ""},
		{`{"installer":{"script":"x"}}`, "hooks"},
	}
	for _, c := range cases {
		if got := strings.Join(ManifestFlags([]byte(c.json)), ","); got != c.want {
			t.Errorf("%s: got %q want %q", c.json, got, c.want)
		}
	}
}

func TestScoopDepends(t *testing.T) {
	got := ScoopDepends([]any{"7zip", "main/curl", "versions/ffmpeg-shared-4.4.1", "innounp"})
	if strings.Join(got, ",") != "main/curl,versions/ffmpeg-shared-4.4.1" {
		t.Fatalf("%v", got)
	}
	if g := ScoopDepends("git"); len(g) != 1 || g[0] != "git" {
		t.Fatalf("%v", g)
	}
	if ScoopDepends(nil) != nil {
		t.Fatal("nil")
	}
}
