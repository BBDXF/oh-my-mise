package server

import (
	"bytes"
	"context"
	"sync"
	"time"
)

// Job is a long-running operation (install, refresh, ...). Jobs run one at a time, in submit order, so
// two mise operations never fight over the same data directory.
type Job struct {
	ID      string     `json:"id"`
	Kind    string     `json:"kind"`
	Title   string     `json:"title"`
	Status  string     `json:"status"` // queued | running | done | failed
	Error   string     `json:"error,omitempty"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`

	run func(ctx context.Context, w *logWriter) error
	log logWriter
}

// logWriter is an append-only buffer that wakes subscribers on every write.
type logWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	subs map[chan struct{}]struct{}
	done bool
}

func (l *logWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	l.buf.Write(p)
	l.notify()
	l.mu.Unlock()
	return len(p), nil
}

func (l *logWriter) notify() {
	for ch := range l.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (l *logWriter) finish() {
	l.mu.Lock()
	l.done = true
	l.notify()
	l.mu.Unlock()
}

// readFrom returns the bytes after offset and whether the job has finished.
func (l *logWriter) readFrom(off int) ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buf.Bytes()
	if off > len(b) {
		off = len(b)
	}
	return append([]byte(nil), b[off:]...), l.done
}

func (l *logWriter) subscribe() (chan struct{}, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.subs == nil {
		l.subs = map[chan struct{}]struct{}{}
	}
	ch := make(chan struct{}, 1)
	l.subs[ch] = struct{}{}
	return ch, func() { l.mu.Lock(); delete(l.subs, ch); l.mu.Unlock() }
}

type Jobs struct {
	mu    sync.Mutex
	list  []*Job
	queue chan *Job
	seq   int
}

const keepJobs = 50

func NewJobs(ctx context.Context) *Jobs {
	j := &Jobs{queue: make(chan *Job, 256)}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case job := <-j.queue:
				j.exec(ctx, job)
			}
		}
	}()
	return j
}

func (j *Jobs) exec(ctx context.Context, job *Job) {
	j.mu.Lock()
	job.Status = "running"
	job.Started = time.Now()
	j.mu.Unlock()
	err := job.run(ctx, &job.log)
	j.mu.Lock()
	now := time.Now()
	job.Ended = &now
	if err != nil {
		job.Status, job.Error = "failed", err.Error()
	} else {
		job.Status = "done"
	}
	j.mu.Unlock()
	job.log.finish()
}

// Submit queues a job and returns it (a copy-safe pointer; read fields through Snapshot).
func (j *Jobs) Submit(kind, title string, run func(ctx context.Context, w *logWriter) error) *Job {
	j.mu.Lock()
	j.seq++
	job := &Job{ID: itoa(j.seq), Kind: kind, Title: title, Status: "queued", Started: time.Now(), run: run}
	j.list = append(j.list, job)
	if len(j.list) > keepJobs { // drop the oldest finished ones
		for i, o := range j.list {
			if o.Status == "done" || o.Status == "failed" {
				j.list = append(j.list[:i], j.list[i+1:]...)
				break
			}
		}
	}
	j.mu.Unlock()
	j.queue <- job
	return job
}

func (j *Jobs) Get(id string) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, o := range j.list {
		if o.ID == id {
			return o
		}
	}
	return nil
}

// Snapshot copies the public fields under the lock.
func (j *Jobs) Snapshot(job *Job) Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	return Job{ID: job.ID, Kind: job.Kind, Title: job.Title, Status: job.Status, Error: job.Error, Started: job.Started, Ended: job.Ended}
}

func (j *Jobs) All() []Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Job, 0, len(j.list))
	for i := len(j.list) - 1; i >= 0; i-- {
		o := j.list[i]
		out = append(out, Job{ID: o.ID, Kind: o.Kind, Title: o.Title, Status: o.Status, Error: o.Error, Started: o.Started, Ended: o.Ended})
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
