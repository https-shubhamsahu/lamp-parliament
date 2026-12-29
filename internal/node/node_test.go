package node

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/https-shubhamsahu/lamp-parliament/internal/raft"
)

// fleet runs real nodes on this machine, over real sockets.
type fleet struct {
	t      *testing.T
	debate time.Duration
	ports  []int
	dirs   []string
	stop   []func()
	nodes  []*Node
}

func newFleet(t *testing.T, devices int) *fleet {
	f := &fleet{t: t, debate: time.Second, stop: make([]func(), devices), nodes: make([]*Node, devices)}
	for range devices {
		l, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		f.ports = append(f.ports, l.Addr().(*net.TCPAddr).Port)
		l.Close()
		f.dirs = append(f.dirs, t.TempDir())
	}
	t.Cleanup(func() {
		for i := range f.stop {
			f.unplug(i)
		}
	})
	return f
}

func (f *fleet) plug(i, seats int) {
	f.t.Helper()
	var others []string
	for j, p := range f.ports {
		if j != i {
			others = append(others, fmt.Sprintf("127.0.0.1:%d", p))
		}
	}
	n, err := New(Config{House: "test", Seats: seats, Port: f.ports[i], Dir: f.dirs[i], Debate: f.debate, Version: "t", Beacons: others, Location: time.UTC}, http.NotFoundHandler())
	if err != nil {
		f.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- n.Run(ctx) }()
	f.nodes[i] = n
	f.stop[i] = func() {
		cancel()
		if err := <-done; err != nil {
			f.t.Errorf("device %d: %v", i, err)
		}
	}
}

func (f *fleet) unplug(i int) {
	if f.stop[i] != nil {
		f.stop[i]()
		f.stop[i] = nil
	}
}

func (f *fleet) wait(i int, what string, ok func(View) bool) View {
	f.t.Helper()
	late := time.After(15 * time.Second)
	for {
		v, changed := f.nodes[i].Watch()
		if ok(v) {
			return v
		}
		select {
		case <-changed:
		case <-late:
			v.Members = nil
			b, _ := json.Marshal(v)
			f.t.Fatalf("device %d: waited too long for: %s\n%s", i, what, b)
		}
	}
}

func (f *fleet) press(i int) int {
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/press", f.ports[i]), nil)
	req.Header.Set("X-Switch", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestAFleetDecides(t *testing.T) {
	t.Parallel()
	f := newFleet(t, 4) // three seats, so one device ends up in the gallery
	for i := range 3 {
		f.plug(i, 3)
	}
	seats := map[int]bool{}
	for i := range 3 {
		seats[f.wait(i, "a Speaker", func(v View) bool { return v.Speaker != 0 }).Me] = true
	}
	if len(seats) != 3 || seats[0] {
		t.Fatalf("want three different seats, got %v", seats)
	}
	f.plug(3, 3)
	f.wait(3, "the gallery", func(v View) bool { return v.Phase == "gallery" })

	// Press from the gallery: the request goes to a member and on to the Speaker.
	if code := f.press(3); code != http.StatusAccepted {
		t.Fatalf("press: %d", code)
	}
	for i := range 3 {
		v := f.wait(i, "the first result", func(v View) bool { return v.State.Last != nil })
		if !v.State.Lamp || v.State.Last.Ayes != 2 || v.State.Last.Noes != 1 || len(v.State.Last.Speeches) != 3 {
			t.Fatalf("device %d: %+v", i, v.State.Last)
		}
	}

	// One member away: the House still sits. Two away: it cannot.
	f.unplug(0)
	f.wait(1, "a Speaker without device 0", func(v View) bool { return v.Speaker != 0 && len(v.Present) == 2 })
	for f.press(1) != http.StatusAccepted {
		time.Sleep(100 * time.Millisecond)
	}
	f.wait(1, "a second result", func(v View) bool { return v.State.Last.ID == 2 })
	f.unplug(2)
	f.wait(1, "no quorum", func(v View) bool { return v.Speaker == 0 })
	if code := f.press(1); code != http.StatusServiceUnavailable {
		t.Fatalf("a lone member accepted a motion: %d", code)
	}

	// Both come back with their disks and read what they missed.
	f.plug(0, 3)
	f.plug(2, 3)
	a := f.wait(0, "catching up", func(v View) bool { return v.State.Last != nil && v.State.Last.ID == 2 && v.Speaker != 0 })
	b := f.wait(1, "a Speaker again", func(v View) bool { return v.Speaker != 0 })
	if a.State.Lamp != b.State.Lamp || a.State.Motions != b.State.Motions {
		t.Fatalf("members disagree: %+v %+v", a.State, b.State)
	}
}

// A rolling update restarts members during a debate. They must still vote.
func TestRestartedMembersStillVote(t *testing.T) {
	t.Parallel()
	f := newFleet(t, 3)
	f.debate = 5 * time.Second
	for i := range 3 {
		f.plug(i, 3)
	}
	speaker := 0
	for i := range 3 {
		if v := f.wait(i, "a Speaker", func(v View) bool { return v.Speaker != 0 }); v.Me == v.Speaker {
			speaker = i
		}
	}
	late := (speaker + 1) % 3
	f.press(speaker)
	f.wait(late, "the motion", func(v View) bool { return v.State.Motion != nil })
	time.Sleep(3500 * time.Millisecond) // so its own clock ends long after the Speaker's
	f.unplug(late)
	f.plug(late, 3)
	v := f.wait(speaker, "the result", func(v View) bool { return v.State.Last != nil })
	if len(v.State.Last.Votes) != 3 {
		t.Fatalf("only %d of 3 members voted: %v", len(v.State.Last.Votes), v.State.Last.Votes)
	}
}

func TestMinutesSurviveATornLine(t *testing.T) {
	dir := t.TempDir()
	s, _, _, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := func(term uint64, s string) raft.Entry {
		return raft.Entry{Term: term, Data: json.RawMessage(`"` + s + `"`)}
	}
	for _, step := range []struct {
		after   uint64
		entries []raft.Entry
	}{{0, []raft.Entry{e(1, "a"), e(1, "b"), e(1, "c")}}, {1, []raft.Entry{e(2, "a much longer line than before")}}, {2, []raft.Entry{e(2, "d")}}} {
		if err := s.Append(step.after, step.entries); err != nil {
			t.Fatal(err)
		}
	}
	s.SaveVote(2, 3)
	s.Close()
	path := filepath.Join(dir, "minutes.jsonl")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"t":3,"d":"half a li`)
	f.Close()

	s, vote, log, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 3 || string(log[1].Data) != `"a much longer line than before"` || vote != (ballot{2, 3}) {
		t.Fatalf("got %v %v", log, vote)
	}
	if err := s.Append(3, []raft.Entry{e(4, "e")}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, _, log, err = openStore(dir); err != nil || len(log) != 4 || log[3].Term != 4 {
		t.Fatalf("after the torn line: %v %v", log, err)
	}
	os.WriteFile(path, []byte("{\"t\":1,\"d\":1}\nrubbish\n{\"t\":1,\"d\":1}\n"), 0o644)
	if _, _, _, err = openStore(dir); err == nil {
		t.Fatal("damaged minutes must not be read as if nothing happened")
	}
}
