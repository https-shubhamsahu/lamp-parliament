package raft

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// disk is a member's storage; it survives a restart of the member.
type disk struct {
	term uint64
	vote int
	log  []Entry
}

func (d *disk) SaveVote(t uint64, v int) error { d.term, d.vote = t, v; return nil }
func (d *disk) Append(after uint64, e []Entry) error {
	if after > uint64(len(d.log)) {
		return fmt.Errorf("hole after %d, have %d", after, len(d.log))
	}
	d.log = append(d.log[:after:after], e...)
	return nil
}

// world is a House in memory with a network that loses, repeats and reorders messages.
type world struct {
	t       *testing.T
	rnd     *rand.Rand
	n       int
	disks   []*disk
	members []*Core // nil: unplugged
	side    []int   // members talk only to their own side
	wire    []Message
	drop    float64
	leaders map[uint64]int    // term -> who led it
	final   map[uint64]string // index -> entry; must never change
	seen    []uint64
	seed    uint64
}

func newWorld(t *testing.T, n int, seed uint64) *world {
	w := &world{t: t, rnd: rand.New(rand.NewPCG(seed, 7)), n: n, seed: seed, leaders: map[uint64]int{}, final: map[uint64]string{},
		disks: make([]*disk, n+1), members: make([]*Core, n+1), side: make([]int, n+1), seen: make([]uint64, n+1)}
	for id := 1; id <= n; id++ {
		w.disks[id] = &disk{}
		w.plug(id)
	}
	return w
}

func (w *world) plug(id int) {
	d := w.disks[id]
	w.seed++
	hello, _ := json.Marshal(fmt.Sprintf("speaker %d", id))
	w.members[id] = New(id, w.n, d.term, d.vote, slices.Clone(d.log), func() json.RawMessage { return hello }, d, w.seed)
	w.seen[id] = 0
}

func (w *world) unplug(id int) { w.members[id] = nil }

func (w *world) step() {
	for id := 1; id <= w.n; id++ {
		if c := w.members[id]; c != nil {
			c.Tick()
			w.collect(id)
		}
	}
	pending := w.wire
	w.wire = nil
	w.rnd.Shuffle(len(pending), func(i, j int) { pending[i], pending[j] = pending[j], pending[i] })
	for _, m := range pending {
		if w.drop > 0 && w.rnd.Float64() < w.drop/3 {
			w.wire = append(w.wire, m) // late, or delivered twice
		}
		if w.rnd.Float64() < w.drop || w.side[m.From] != w.side[m.To] || w.members[m.To] == nil {
			continue
		}
		w.members[m.To].Step(m)
		w.collect(m.To)
	}
}

func (w *world) collect(id int) {
	c := w.members[id]
	if c.Err() != nil {
		w.t.Fatalf("seed %d: member %d stopped: %v", w.seed, id, c.Err())
	}
	for _, m := range c.Out { // through JSON, as on the real network
		b, _ := json.Marshal(m)
		var copied Message
		if err := json.Unmarshal(b, &copied); err != nil {
			w.t.Fatal(err)
		}
		w.wire = append(w.wire, copied)
	}
	c.Out = nil
	if c.Role() == Leader {
		if other, ok := w.leaders[c.Term()]; ok && other != id {
			w.t.Fatalf("two leaders in term %d: %d and %d", c.Term(), other, id)
		}
		w.leaders[c.Term()] = id
	}
	first, entries := c.Committed()
	for i, e := range entries {
		at, got := first+uint64(i), fmt.Sprintf("%d/%s", e.Term, e.Data)
		if want, ok := w.final[at]; ok && want != got {
			w.t.Fatalf("entry %d changed after it was final: %q became %q on member %d", at, want, got, id)
		}
		w.final[at] = got
		w.seen[id] = at
	}
}

func (w *world) run(ticks int) {
	for range ticks {
		w.step()
	}
}

func (w *world) leader() *Core {
	var best *Core
	for _, c := range w.members {
		if c != nil && c.Role() == Leader && (best == nil || c.Term() > best.Term()) {
			best = c
		}
	}
	return best
}

func (w *world) propose(s string) bool {
	b, _ := json.Marshal(s)
	l := w.leader()
	return l != nil && l.Propose(b)
}

func (w *world) agree() {
	w.t.Helper()
	for id := 2; id <= w.n; id++ {
		if w.seen[id] != w.seen[1] {
			w.t.Fatalf("member %d has read up to %d, member 1 up to %d", id, w.seen[id], w.seen[1])
		}
	}
}

func TestElectsOneSpeakerAndCommits(t *testing.T) {
	for _, n := range []int{1, 3, 5} {
		w := newWorld(t, n, 1)
		w.run(60)
		if !w.propose("motion") {
			t.Fatalf("n=%d: no leader after 60 ticks", n)
		}
		w.run(10)
		w.agree()
		if len(w.final) != 2 {
			t.Fatalf("n=%d: want speaker + motion, got %v", n, w.final)
		}
	}
}

func TestNoQuorumNoDecision(t *testing.T) {
	w := newWorld(t, 5, 2)
	w.run(60)
	lead := w.leader().id
	for id, cut := 1, 0; cut < 3; id++ {
		if id != lead {
			w.unplug(id)
			cut++
		}
	}
	w.propose("sneaky")
	before := len(w.final)
	w.run(200)
	if len(w.final) != before {
		t.Fatal("two of five members made a decision")
	}
	if w.leader() != nil {
		t.Fatal("a leader without a majority must step down")
	}
	for id := 1; id <= 5; id++ {
		if w.members[id] == nil {
			w.plug(id)
		}
	}
	w.run(100)
	w.propose("after")
	w.run(20)
	w.agree()
}

func TestReturningMemberDoesNotUnseatTheSpeaker(t *testing.T) {
	w := newWorld(t, 3, 3)
	w.run(60)
	lead, term := w.leader().id, w.leader().Term()
	away := lead%3 + 1
	w.side[away] = 1
	w.run(300)
	for i := range 20 {
		w.propose(fmt.Sprint("missed ", i))
		w.run(1)
	}
	w.side[away] = 0
	w.run(40)
	if l := w.leader(); l == nil || l.id != lead || l.Term() != term {
		t.Fatal("the speaker changed because an absent member came back")
	}
	w.agree()
}

// A long random session: lost and repeated messages, splits, power cuts.
func TestChaos(t *testing.T) {
	sessions := 300
	if testing.Short() {
		sessions = 40
	}
	total := 0
	for seed := range sessions {
		n := 3 + 2*(seed%2)
		w := newWorld(t, n, uint64(seed)*1000+11)
		w.drop = 0.25
		for i := range 600 {
			w.step()
			if w.rnd.Float64() < 0.3 {
				w.propose(fmt.Sprint(seed, "-", i))
			}
			switch p := w.rnd.Float64(); {
			case p < 0.01:
				for id := 1; id <= n; id++ {
					w.side[id] = w.rnd.IntN(2)
				}
			case p < 0.03:
				clear(w.side)
			case p < 0.05:
				w.unplug(1 + w.rnd.IntN(n))
			case p < 0.10:
				if id := 1 + w.rnd.IntN(n); w.members[id] == nil {
					w.plug(id)
				}
			}
		}
		w.drop = 0
		clear(w.side)
		for id := 1; id <= n; id++ {
			if w.members[id] == nil {
				w.plug(id)
			}
		}
		w.run(120)
		if !w.propose("last word") {
			t.Fatalf("seed %d: no leader after the network healed", seed)
		}
		w.run(20)
		w.agree()
		total += len(w.final)
	}
	t.Logf("%d sessions, %d final entries, none changed", sessions, total)
}

// The next three cover moments that random sessions almost never hit.

func restore(id, n int, d *disk) *Core {
	return New(id, n, d.term, d.vote, slices.Clone(d.log), func() json.RawMessage { return json.RawMessage(`"hello"`) }, d, 1)
}

func ask(c *Core, m Message) Message {
	m.To = c.id
	c.Out = nil
	c.Step(m)
	if len(c.Out) != 1 {
		panic(fmt.Sprintf("want one answer, got %v", c.Out))
	}
	return c.Out[0]
}

func TestVoteSurvivesAPowerCut(t *testing.T) {
	d := &disk{}
	if ask(restore(1, 3, d), Message{Kind: Vote, From: 2, Term: 5}).Reject {
		t.Fatal("first candidate should get the vote")
	}
	c := restore(1, 3, d) // power cut
	if !ask(c, Message{Kind: Vote, From: 3, Term: 5}).Reject {
		t.Fatal("voted twice in one term")
	}
	if ask(c, Message{Kind: Vote, From: 2, Term: 5}).Reject {
		t.Fatal("the same candidate may ask again")
	}
}

func TestRefusesACandidateWithMissingMinutes(t *testing.T) {
	d := &disk{term: 3, log: []Entry{{Term: 1}, {Term: 3}}}
	for _, m := range []Message{{Index: 1, LogTerm: 1}, {Index: 9, LogTerm: 2}, {Index: 1, LogTerm: 3}} {
		for _, k := range []Kind{PreVote, Vote} {
			m.Kind, m.From, m.Term = k, 2, 9
			if !ask(restore(1, 3, d), m).Reject {
				t.Fatalf("%s: accepted a candidate whose last entry is %d in term %d", k, m.Index, m.LogTerm)
			}
		}
	}
	if ask(restore(1, 3, d), Message{Kind: Vote, From: 2, Term: 9, Index: 2, LogTerm: 3}).Reject {
		t.Fatal("refused a candidate with complete minutes")
	}
}

// Raft paper, figure 8: an entry from an old term can sit on a majority and
// still be overwritten, so holding copies is not enough to make it final.
func TestOldEntriesAreNotFinalByCountingCopies(t *testing.T) {
	d := &disk{term: 3, log: []Entry{{Term: 2}}}
	c := restore(1, 5, d)
	for c.Role() != PreCandidate {
		c.Tick()
	}
	for _, k := range []Kind{PreVoteResp, VoteResp} {
		for _, from := range []int{2, 3} {
			c.Step(Message{Kind: k, From: from, To: 1, Term: 4})
		}
	}
	if c.Role() != Leader || c.Term() != 4 {
		t.Fatalf("want leader in term 4, got role %d term %d", c.Role(), c.Term())
	}
	for _, from := range []int{2, 3, 4} {
		c.Step(Message{Kind: AppendResp, From: from, To: 1, Term: 4, Index: 1})
	}
	if c.Commit() != 0 {
		t.Fatal("an entry from term 2 became final in term 4 by counting copies")
	}
	for _, from := range []int{2, 3} {
		c.Step(Message{Kind: AppendResp, From: from, To: 1, Term: 4, Index: 2})
	}
	if c.Commit() != 2 {
		t.Fatalf("commit is %d, want 2", c.Commit())
	}
}
