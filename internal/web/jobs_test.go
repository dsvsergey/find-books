package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"findbooks/internal/extract"
	"findbooks/internal/index"
	"findbooks/internal/scan"
)

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

// block is a job that runs until released or canceled.
func block(started chan<- string, name string, release <-chan struct{}) jobFunc {
	return func(ctx context.Context, p progress) (any, error) {
		started <- name
		p(1, 3, name)
		select {
		case <-release:
			return name, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func TestJobsRunInOrder(t *testing.T) {
	j := newJobs()
	defer j.stop(time.Second)
	started, release := make(chan string, 9), make(chan struct{})
	a, b, c := j.add("x", block(started, "a", release)), j.add("x", block(started, "b", release)), j.add("x", block(started, "c", release))
	if got := <-started; got != "a" {
		t.Fatal(got)
	}
	eventually(t, "progress", func() bool { s := j.status(""); return s.Job != nil && s.Job.Done == 1 })
	s := j.status("")
	if s.Job.ID != a || s.Job.Total != 3 || s.Job.What != "a" || s.Job.Kind != "x" || s.Queued != 2 || s.Last != nil {
		t.Errorf("status %+v %+v", s, s.Job)
	}
	select {
	case n := <-started:
		t.Fatalf("%s runs at the same time", n)
	case <-time.After(30 * time.Millisecond):
	}
	// cancel one that waits: the current one goes on
	if !j.cancel(b) {
		t.Error("b is not canceled")
	}
	if s := j.status(b); s.Last == nil || s.Last.ID != b || s.Last.Error == "" || s.Job.ID != a || s.Queued != 1 {
		t.Errorf("after canceling b: %+v", s)
	}
	// cancel the current one: the queue goes on
	if !j.cancel(a) {
		t.Error("a is not canceled")
	}
	if got := <-started; got != "c" {
		t.Errorf("then %s", got)
	}
	close(release)
	eventually(t, "c", func() bool { s := j.status(c); return s.Job == nil && s.Last != nil && s.Last.ID == c })
	if s := j.status(c); s.Last.Result != "c" || s.Last.Error != "" {
		t.Errorf("c: %+v", s.Last)
	}
	if j.cancel(a) || j.cancel("nope") {
		t.Error("finished or unknown jobs are canceled")
	}
}

func TestJobsSurvivePanic(t *testing.T) {
	j := newJobs()
	defer j.stop(time.Second)
	a := j.add("x", func(context.Context, progress) (any, error) { panic("boom") })
	b := j.add("x", func(context.Context, progress) (any, error) { return 1, nil })
	eventually(t, "b", func() bool { return j.status(b).Last != nil && j.status(b).Last.ID == b })
	if l := j.status(a).Last; l.ID != a || l.Error == "" || strings.Contains(l.Error, "boom") {
		t.Errorf("a: %+v", l)
	}
}

func TestJobsStop(t *testing.T) {
	j := newJobs()
	started := make(chan string, 2)
	j.add("x", block(started, "a", nil))
	j.add("x", block(started, "b", nil))
	<-started
	if !j.stop(time.Second) {
		t.Error("did not stop in time")
	}
	if len(started) != 0 {
		t.Error("a queued job was started")
	}
	if id := j.add("x", block(started, "c", nil)); id != "" {
		t.Error("a job was accepted after the stop")
	}
	j = newJobs()
	j.add("x", func(context.Context, progress) (any, error) { time.Sleep(300 * time.Millisecond); return nil, nil })
	time.Sleep(20 * time.Millisecond)
	if j.stop(20 * time.Millisecond) {
		t.Error("a stuck job counts as stopped")
	}
}

func TestJobsHistory(t *testing.T) {
	j := newJobs()
	defer j.stop(time.Second)
	var ids []string
	for i := range 60 {
		ids = append(ids, j.add("x", func(context.Context, progress) (any, error) { return i, nil }))
	}
	eventually(t, "all", func() bool { s := j.status(""); return s.Job == nil && s.Last != nil && s.Last.ID == ids[59] })
	if l := j.status(ids[30]).Last; l == nil || l.Result != 30 {
		t.Errorf("job 30: %+v", l)
	}
	if l := j.status(ids[0]).Last; l != nil {
		t.Errorf("the first job is still remembered: %+v", l)
	}
}

// scans is a Deps.Scan that records which libraries it was asked to scan.
type scans struct {
	mu   sync.Mutex
	done []string
	hold chan struct{}
	err  error
}

func (s *scans) scan(ctx context.Context, _ *index.Store, l index.Library, p func(scan.Progress)) (scan.Report, error) {
	s.mu.Lock()
	s.done = append(s.done, l.Name)
	s.mu.Unlock()
	p(scan.Progress{Done: 1, Total: 2})
	if s.hold != nil {
		select {
		case <-s.hold:
		case <-ctx.Done():
			return scan.Report{}, ctx.Err()
		}
	}
	return scan.Report{Added: 1}, s.err
}

func (s *scans) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.done)
}

func newScanEnv(t *testing.T, sc *scans, atStart bool) *env {
	t.Helper()
	st, _ := newStore(t)
	for _, n := range []string{"Нова", "Стара", "Без диска"} {
		l, err := st.AddLibrary(n, "V-"+n, "D-"+n, "r")
		if err != nil {
			t.Fatal(err)
		}
		v := extract.Version
		if n == "Стара" {
			v--
		}
		if err := st.SetExtractVersion(l.ID, v); err != nil {
			t.Fatal(err)
		}
	}
	e := newEnv(t, Deps{Store: st, Scan: sc.scan, ScanAtStart: atStart,
		Root: func(v, _ string) (string, bool) { return "/r", v != "V-Без диска" }})
	t.Cleanup(func() { e.jobs.stop(time.Second) })
	return e
}

func (e *env) status() map[string]any {
	e.t.Helper()
	w := e.get("/api/status")
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || w.Code != 200 {
		e.t.Fatalf("status: %d %s", w.Code, w.Body)
	}
	return m
}

func (e *env) postJSON(target, body string) (int, map[string]any) {
	e.t.Helper()
	w := e.do("POST", target, body, e.origin)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func TestRescan(t *testing.T) {
	sc := &scans{}
	e := newScanEnv(t, sc, false)
	var m struct {
		Libraries []struct {
			Name  string
			Stale bool
		}
	}
	if err := json.Unmarshal(e.get("/api/libraries").Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, l := range m.Libraries {
		if l.Stale != (l.Name == "Стара") {
			t.Errorf("stale: %+v", l)
		}
	}
	code, r := e.postJSON("/api/rescan", "{}")
	if code != 200 || r["id"] == "" {
		t.Fatalf("rescan: %d %v", code, r)
	}
	eventually(t, "scan", func() bool { return e.status()["last"] != nil })
	if got := sc.names(); !slices.Equal(got, []string{"Нова", "Стара"}) {
		t.Errorf("scanned %q", got)
	}
	last := e.status()["last"].(map[string]any)
	if last["kind"] != "scan" || last["error"] != "" || !strings.Contains(fmt.Sprint(last["result"]), "added:1") {
		t.Errorf("last = %v", last)
	}
}

func TestRescanQueuesOnce(t *testing.T) {
	sc := &scans{hold: make(chan struct{})}
	e := newScanEnv(t, sc, false)
	_, a := e.postJSON("/api/rescan", "{}")
	eventually(t, "first", func() bool { return len(sc.names()) == 1 })
	_, b := e.postJSON("/api/rescan", "{}")
	_, c := e.postJSON("/api/rescan", "{}")
	if a["id"] == b["id"] || b["id"] != c["id"] || e.status()["queued"] != 1.0 {
		t.Errorf("ids %v %v %v, status %v", a, b, c, e.status())
	}
	// the state is the server's: any later request sees it
	s := e.status()["job"].(map[string]any)
	if s["id"] != a["id"] || s["done"] != 1.0 || s["total"] != 2.0 || s["what"] != "Нова" {
		t.Errorf("job %v", s)
	}
	// the list answers meanwhile
	if w := e.get("/api/list"); w.Code != 200 {
		t.Errorf("list: %d", w.Code)
	}
	if code, _ := e.postJSON("/api/cancel", `{"id":"`+a["id"].(string)+`"}`); code != 200 {
		t.Errorf("cancel: %d", code)
	}
	eventually(t, "next round", func() bool { return len(sc.names()) == 2 })
	if got := sc.names(); !slices.Equal(got, []string{"Нова", "Нова"}) { // the first round stopped as a whole
		t.Errorf("scanned %q", got)
	}
	close(sc.hold)
	eventually(t, "end", func() bool { s := e.status(); return s["job"] == nil && s["queued"] == 0.0 })
	if code, _ := e.postJSON("/api/cancel", `{"id":"nope"}`); code != 404 {
		t.Errorf("cancel of nothing: %d", code)
	}
	for _, p := range []string{"/api/rescan", "/api/cancel"} {
		if w := e.do("POST", p, "{}", nil); w.Code != 403 {
			t.Errorf("%s without Origin: %d", p, w.Code)
		}
	}
}

func TestRescanReportsErrors(t *testing.T) {
	sc := &scans{err: errors.New("boom /secret/path")}
	e := newScanEnv(t, sc, false)
	e.postJSON("/api/rescan", "{}")
	eventually(t, "scan", func() bool { return e.status()["last"] != nil })
	if got := sc.names(); len(got) != 2 {
		t.Errorf("an error stopped the round: %q", got)
	}
	if s := e.get("/api/status").Body.String(); strings.Contains(s, "/secret") || !strings.Contains(s, `"failed":true`) {
		t.Errorf("status %s", s)
	}
}

func TestScanAtStart(t *testing.T) {
	for _, atStart := range []bool{true, false} {
		sc := &scans{}
		e := newScanEnv(t, sc, atStart)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- e.Serve(ctx) }()
		if atStart {
			eventually(t, "scan", func() bool { return e.status()["last"] != nil })
		} else {
			time.Sleep(100 * time.Millisecond)
		}
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		want := []string{"Нова"}
		if !atStart {
			want = nil
		}
		if got := sc.names(); !slices.Equal(got, want) {
			t.Errorf("at start %v: scanned %q", atStart, got)
		}
	}
}

func TestServeStopsDuringScan(t *testing.T) {
	sc := &scans{hold: make(chan struct{})}
	e := newScanEnv(t, sc, true)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	eventually(t, "scan", func() bool { return len(sc.names()) == 1 })
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil || time.Since(start) > 3*time.Second {
			t.Errorf("Serve = %v after %v", err, time.Since(start))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop")
	}
}
