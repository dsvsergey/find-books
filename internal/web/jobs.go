package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"findbooks/internal/extract"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/scan"
)

// progress tells how far a job is and what it is busy with.
type progress func(done, total int, what string)

// jobFunc does the work of a job. Its result is shown to the page.
type jobFunc func(ctx context.Context, p progress) (any, error)

// keptResults is how many finished jobs are remembered.
const keptResults = 50

type job struct {
	id, kind string
	once     string
	run      jobFunc
	discard  func()             // of a job that never runs; may be nil
	cancel   context.CancelFunc // of the running job
	state    jsonJob
}

func (n *job) drop() {
	if n.discard != nil {
		n.discard()
	}
}

type jsonJob struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	What  string `json:"what"`
}

type jsonResult struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Error  string `json:"error"`
	Result any    `json:"result"`
}

type jsonStatus struct {
	Job    *jsonJob    `json:"job"`
	Queued int         `json:"queued"`
	Last   *jsonResult `json:"last"`
}

// jobs runs what changes the index, one after another.
type jobs struct {
	mu       sync.Mutex
	queue    []*job
	current  *job
	finished []jsonResult
	stopped  bool
	idle     chan struct{} // closed when nothing runs
}

func newJobs() *jobs {
	idle := make(chan struct{})
	close(idle)
	return &jobs{idle: idle}
}

// add queues a job and returns its id, "" after stop. discard is called if
// the job will never run.
func (j *jobs) add(kind string, run jobFunc, discard ...func()) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.addLocked(&job{kind: kind, run: run}, discard...)
}

// addOnce is add unless a job added under the same name already waits.
func (j *jobs) addOnce(kind, once string, run jobFunc) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, q := range j.queue {
		if q.once == once {
			return q.id
		}
	}
	return j.addLocked(&job{kind: kind, once: once, run: run})
}

func (j *jobs) addLocked(n *job, discard ...func()) string {
	for _, d := range discard {
		n.discard = d
	}
	if j.stopped {
		n.drop()
		return ""
	}
	n.id = rand.Text()
	n.state = jsonJob{ID: n.id, Kind: n.kind}
	j.queue = append(j.queue, n)
	if j.current == nil {
		j.idle = make(chan struct{})
		j.nextLocked()
	}
	return n.id
}

// nextLocked starts the first waiting job.
func (j *jobs) nextLocked() {
	if len(j.queue) == 0 || j.stopped {
		j.current = nil
		close(j.idle)
		return
	}
	n := j.queue[0]
	j.queue = j.queue[1:]
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	j.current = n
	go func() {
		defer cancel()
		result, err := j.call(ctx, n)
		j.mu.Lock()
		defer j.mu.Unlock()
		j.finishLocked(n, result, err)
		j.nextLocked()
	}()
}

var errJobPanic = errors.New("job panic")

func (j *jobs) call(ctx context.Context, n *job) (result any, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, errJobPanic
		}
	}()
	return n.run(ctx, func(done, total int, what string) {
		j.mu.Lock()
		defer j.mu.Unlock()
		n.state.Done, n.state.Total, n.state.What = done, total, what
	})
}

func (j *jobs) finishLocked(n *job, result any, err error) {
	r := jsonResult{ID: n.id, Kind: n.kind, Result: result}
	switch {
	case errors.Is(err, context.Canceled):
		r.Error = i18n.T(i18n.KeyWebCanceled)
	case err != nil:
		r.Error = jobError(err)
	}
	j.finished = append(j.finished, r)
	if len(j.finished) > keptResults {
		j.finished = slices.Delete(j.finished, 0, len(j.finished)-keptResults)
	}
}

// shownError is an error whose text is fit for the page.
type shownError struct{ text string }

func (e shownError) Error() string { return e.text }

// jobError is what the page shows; other texts may hold paths.
func jobError(err error) string {
	if s, ok := errors.AsType[shownError](err); ok {
		return s.text
	}
	return i18n.T(i18n.KeyWebJobFailed)
}

// cancel stops a job that runs or waits; false if there is none.
func (j *jobs) cancel(id string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.current != nil && j.current.id == id {
		j.current.cancel()
		return true
	}
	i := slices.IndexFunc(j.queue, func(q *job) bool { return q.id == id })
	if i < 0 {
		return false
	}
	j.queue[i].drop()
	j.finishLocked(j.queue[i], nil, context.Canceled)
	j.queue = slices.Delete(j.queue, i, i+1)
	return true
}

// status reports the running job and a finished one: the last, or id's.
func (j *jobs) status(id string) jsonStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := jsonStatus{Queued: len(j.queue)}
	if j.current != nil {
		state := j.current.state
		s.Job = &state
	}
	for i := len(j.finished) - 1; i >= 0; i-- {
		if r := j.finished[i]; id == "" || r.ID == id {
			s.Last = &r
			break
		}
	}
	return s
}

// stop cancels everything and reports whether the running job ended in time.
func (j *jobs) stop(timeout time.Duration) bool {
	j.mu.Lock()
	j.stopped = true
	for _, q := range j.queue {
		q.drop()
	}
	j.queue = nil
	if j.current != nil {
		j.current.cancel()
	}
	idle := j.idle
	j.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-time.After(timeout):
		return false
	}
}

// ---- rescans

type jsonScan struct {
	Name     string `json:"name"`
	Added    int    `json:"added"`
	Updated  int    `json:"updated"`
	Removed  int    `json:"removed"`
	Problems int    `json:"problems"`
	Failed   bool   `json:"failed"`
}

// rescan brings the libraries on connected disks up to date. One indexed by
// another version of the extraction would be read anew as a whole; that is
// done only when asked for.
func (s *Server) rescan(stale bool) jobFunc {
	return func(ctx context.Context, p progress) (any, error) {
		libs, err := s.d.Store.Libraries()
		if err != nil {
			return nil, err
		}
		out := []jsonScan{}
		for _, l := range libs {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			old, err := s.isStale(l)
			if err != nil {
				return out, err
			}
			if _, online := s.d.Root(l.VolumeID, l.RootRel); !online || old && !stale {
				continue
			}
			p(0, 0, l.Name)
			rep, err := s.d.Scan(ctx, s.d.Store, l, func(sp scan.Progress) { p(sp.Done, sp.Total, l.Name) })
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			out = append(out, jsonScan{l.Name, rep.Added, rep.Updated, rep.Removed, rep.ProblemFiles(), err != nil})
		}
		return out, nil
	}
}

// isStale reports a library indexed by another version. One that was never
// scanned has nothing to read anew.
func (s *Server) isStale(l index.Library) (bool, error) {
	v, err := s.d.Store.ExtractVersion(l.ID)
	return v != extract.Version && !(v == 0 && l.LastScan.IsZero()), err
}

func (s *Server) statusRoute(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, s.jobs.status(r.URL.Query().Get("id")))
}

func (s *Server) rescanRoute(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, map[string]string{"id": s.jobs.addOnce("scan", "rescan", s.rescan(true))})
}

func (s *Server) cancelRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || !s.jobs.cancel(req.ID) {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyWebNoJob))
		return
	}
	reply(w, http.StatusOK, struct{}{})
}
