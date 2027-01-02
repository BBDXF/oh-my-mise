package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

// Client talks to a running daemon on behalf of the CLI.
type Client struct {
	Info Info
	HTTP *http.Client
}

// Connect returns a client for the running daemon, or nil when standalone mode is forced
// (OMM_STANDALONE=1 / --standalone) or no daemon is running. The CLI then just runs the work itself.
func Connect() *Client {
	if os.Getenv("OMM_STANDALONE") != "" && os.Getenv("OMM_STANDALONE") != "0" {
		return nil
	}
	i, ok := Running()
	if !ok {
		return nil
	}
	return &Client{Info: i, HTTP: &http.Client{Timeout: 0}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.Info.Addr+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Info.Token)
	req.Header.Set("X-OMM", "cli")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return fmt.Errorf("daemon: %s", e.Error)
		}
		return fmt.Errorf("daemon: HTTP %d", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

type JobRef struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  string `json:"error"`
}

// Reconcile asks a running daemon to re-read config and re-apply its network plan.
func (c *Client) Reconcile(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/api/reconcile", map[string]any{}, nil)
}

// Submit POSTs a job-creating request and follows the job's log to w until it finishes.
func (c *Client) Submit(ctx context.Context, path string, body any, w io.Writer) error {
	var j JobRef
	if err := c.do(ctx, http.MethodPost, path, body, &j); err != nil {
		return err
	}
	off := 0
	for {
		var r struct {
			Job  JobRef `json:"job"`
			Log  string `json:"log"`
			Next int    `json:"next"`
			Done bool   `json:"done"`
		}
		q := url.Values{"offset": {strconv.Itoa(off)}}
		if err := c.do(ctx, http.MethodGet, "/api/jobs/"+j.ID+"?"+q.Encode(), nil, &r); err != nil {
			return err
		}
		io.WriteString(w, r.Log)
		off = r.Next
		if r.Done {
			if r.Job.Status == "failed" {
				return fmt.Errorf("%s", r.Job.Error)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
