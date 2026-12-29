// Package raft is a small Raft consensus core: leader election with pre-vote,
// log replication and quorum checks for a fixed set of members. It does no
// networking and has no clock. The caller feeds it ticks and messages and
// sends whatever it leaves in Out, so tests can run a whole House in memory.
package raft

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
)

// Timings, in ticks.
const (
	heartbeatTicks = 2
	electionTicks  = 10 // a follower waits between one and two of these
	maxBatch       = 256
)

type Role uint8

const (
	Follower Role = iota
	PreCandidate
	Candidate
	Leader
)

type Kind string

const (
	PreVote     Kind = "prevote"
	PreVoteResp Kind = "prevote-resp"
	Vote        Kind = "vote"
	VoteResp    Kind = "vote-resp"
	Append      Kind = "append"
	AppendResp  Kind = "append-resp"
)

type Entry struct {
	Term uint64          `json:"t"`
	Data json.RawMessage `json:"d"`
}

type Message struct {
	Kind    Kind    `json:"kind"`
	From    int     `json:"from"`
	To      int     `json:"to"`
	Term    uint64  `json:"term"`
	Index   uint64  `json:"index,omitempty"`   // votes: last log index. append: index before Entries. append-resp: matched index, or where to retry
	LogTerm uint64  `json:"logTerm,omitempty"` // term of the entry at Index
	Entries []Entry `json:"entries,omitempty"`
	Commit  uint64  `json:"commit,omitempty"`
	Reject  bool    `json:"reject,omitempty"`
}

// Storage must have the data on disk when a call returns. An error stops the core.
type Storage interface {
	SaveVote(term uint64, votedFor int) error
	// Append drops every entry after index `after` and writes entries there.
	Append(after uint64, entries []Entry) error
}

// Core is one member. Members are numbered 1..n. It is not safe for concurrent use.
type Core struct {
	Out []Message // messages to send; the caller drains it

	id, n    int
	term     uint64
	votedFor int // 0: nobody
	log      []Entry
	commit   uint64
	applied  uint64
	role     Role
	leader   int // 0: unknown

	granted map[int]bool
	next    []uint64
	match   []uint64
	heard   []bool // followers heard from since the last quorum check

	elapsed, timeout, sinceBeat int

	greeting func() json.RawMessage // first entry of every new leader
	store    Storage
	rnd      *rand.Rand
	err      error
}

// New restores a member from what Storage saved before. greeting is written to
// the log each time this member becomes leader; without an entry of its own
// term a leader cannot commit what earlier leaders left behind.
func New(id, n int, term uint64, votedFor int, log []Entry, greeting func() json.RawMessage, store Storage, seed uint64) *Core {
	c := &Core{id: id, n: n, term: term, votedFor: votedFor, log: log, greeting: greeting, store: store,
		rnd: rand.New(rand.NewPCG(seed, uint64(id)))}
	c.resetTimer()
	return c
}

func (c *Core) Role() Role     { return c.role }
func (c *Core) Term() uint64   { return c.term }
func (c *Core) Leader() int    { return c.leader }
func (c *Core) Commit() uint64 { return c.commit }
func (c *Core) Last() uint64   { return uint64(len(c.log)) }
func (c *Core) Err() error     { return c.err }
func (c *Core) quorum() int    { return c.n/2 + 1 }
func (c *Core) resetTimer()    { c.elapsed, c.timeout = 0, electionTicks+c.rnd.IntN(electionTicks) }
func (c *Core) send(m Message) { m.From = c.id; c.Out = append(c.Out, m) }
func (c *Core) termAt(i uint64) uint64 {
	if i == 0 || i > c.Last() {
		return 0
	}
	return c.log[i-1].Term
}

// Match reports how far a member's log is known to agree with the leader's.
func (c *Core) Match(id int) uint64 {
	if c.role != Leader {
		return 0
	}
	return c.match[id]
}

// Committed returns entries that became final since the last call, with the index of the first.
func (c *Core) Committed() (first uint64, entries []Entry) {
	first = c.applied + 1
	entries = c.log[c.applied:c.commit]
	c.applied = c.commit
	return first, entries
}

// Propose adds an entry to the leader's log. It is final only once Committed returns it.
func (c *Core) Propose(data json.RawMessage) bool {
	if c.role != Leader || c.err != nil {
		return false
	}
	c.appendLocal(Entry{Term: c.term, Data: data})
	c.broadcast()
	return c.err == nil
}

func (c *Core) Tick() {
	if c.err != nil {
		return
	}
	c.elapsed++
	if c.role != Leader {
		if c.elapsed >= c.timeout {
			c.campaign(PreCandidate)
		}
		return
	}
	if c.elapsed >= electionTicks { // a leader who cannot reach a majority steps down
		alive := 1
		for id := 1; id <= c.n; id++ {
			if c.heard[id] {
				alive++
				c.heard[id] = false
			}
		}
		if alive < c.quorum() {
			c.follow(c.term, 0)
			return
		}
		c.elapsed = 0
	}
	if c.sinceBeat++; c.sinceBeat >= heartbeatTicks {
		c.broadcast()
	}
}

func (c *Core) follow(term uint64, leader int) {
	if term != c.term {
		c.term, c.votedFor = term, 0
		c.saveVote()
	}
	c.role, c.leader = Follower, leader
	c.resetTimer()
}

func (c *Core) campaign(role Role) {
	c.role, c.leader, c.granted = role, 0, map[int]bool{c.id: true}
	kind, term := PreVote, c.term+1
	if role == Candidate {
		kind = Vote
		c.term, c.votedFor = term, c.id
		c.saveVote()
	}
	c.resetTimer()
	if c.err != nil {
		return
	}
	if len(c.granted) >= c.quorum() { // a House of one
		c.won()
		return
	}
	for id := 1; id <= c.n; id++ {
		if id != c.id {
			c.send(Message{Kind: kind, To: id, Term: term, Index: c.Last(), LogTerm: c.termAt(c.Last())})
		}
	}
}

func (c *Core) won() {
	if c.role == PreCandidate {
		c.campaign(Candidate)
		return
	}
	c.role, c.leader = Leader, c.id
	c.elapsed = 0
	c.next, c.match, c.heard = make([]uint64, c.n+1), make([]uint64, c.n+1), make([]bool, c.n+1)
	for id := range c.next {
		c.next[id] = c.Last() + 1
	}
	c.appendLocal(Entry{Term: c.term, Data: c.greeting()})
	c.broadcast()
}

func (c *Core) Step(m Message) {
	if c.err != nil || m.To != c.id || m.From < 1 || m.From > c.n || m.From == c.id {
		return
	}
	asking := m.Kind == PreVote || m.Kind == Vote
	switch {
	case m.Term > c.term:
		if asking && c.leader != 0 && c.elapsed < electionTicks {
			return // our leader is alive; do not let a returning member unseat them
		}
		if m.Kind != PreVote && !(m.Kind == PreVoteResp && !m.Reject) { // those name a term nobody has started
			leader := 0
			if m.Kind == Append {
				leader = m.From
			}
			c.follow(m.Term, leader)
		}
	case m.Term < c.term:
		// Answer with our term so that an outdated leader or candidate steps down.
		switch m.Kind {
		case Append:
			c.send(Message{Kind: AppendResp, To: m.From, Term: c.term, Reject: true})
		case PreVote:
			c.send(Message{Kind: PreVoteResp, To: m.From, Term: c.term, Reject: true})
		case Vote:
			c.send(Message{Kind: VoteResp, To: m.From, Term: c.term, Reject: true})
		}
		return
	}
	if c.err != nil {
		return
	}
	switch m.Kind {
	case PreVote, Vote:
		c.onVote(m)
	case PreVoteResp, VoteResp:
		if (m.Kind == PreVoteResp) != (c.role == PreCandidate) || (c.role != PreCandidate && c.role != Candidate) || m.Reject {
			return
		}
		if c.granted[m.From] = true; len(c.granted) >= c.quorum() {
			c.won()
		}
	case Append:
		c.onAppend(m)
	case AppendResp:
		c.onAppendResp(m)
	}
}

func (c *Core) onVote(m Message) {
	last := c.Last()
	complete := m.LogTerm > c.termAt(last) || (m.LogTerm == c.termAt(last) && m.Index >= last)
	free := c.votedFor == m.From || (c.votedFor == 0 && c.leader == 0)
	if m.Kind == PreVote {
		// Granting a pre-vote promises nothing, so it is not saved.
		ok := complete && (m.Term > c.term || free)
		term := c.term
		if ok {
			term = m.Term
		}
		c.send(Message{Kind: PreVoteResp, To: m.From, Term: term, Reject: !ok})
		return
	}
	ok := complete && free
	if ok {
		c.votedFor = m.From
		c.resetTimer()
		if c.saveVote(); c.err != nil {
			return
		}
	}
	c.send(Message{Kind: VoteResp, To: m.From, Term: c.term, Reject: !ok})
}

func (c *Core) onAppend(m Message) {
	c.follow(c.term, m.From)
	if m.Index < c.commit { // old news: everything up to commit is already settled
		c.send(Message{Kind: AppendResp, To: m.From, Term: c.term, Index: c.commit})
		return
	}
	if m.Index > c.Last() || c.termAt(m.Index) != m.LogTerm {
		c.send(Message{Kind: AppendResp, To: m.From, Term: c.term, Index: min(c.Last(), m.Index-1), Reject: true})
		return
	}
	at, fresh := m.Index, m.Entries
	for len(fresh) > 0 && at < c.Last() && c.termAt(at+1) == fresh[0].Term {
		at, fresh = at+1, fresh[1:]
	}
	if len(fresh) > 0 {
		if at < c.commit {
			c.err = fmt.Errorf("leader %d wants to rewrite final entry %d", m.From, at+1)
			return
		}
		if c.err = c.store.Append(at, fresh); c.err != nil {
			return
		}
		c.log = append(c.log[:at:at], fresh...)
	}
	end := m.Index + uint64(len(m.Entries))
	c.commit = max(c.commit, min(m.Commit, end))
	c.send(Message{Kind: AppendResp, To: m.From, Term: c.term, Index: end})
}

func (c *Core) onAppendResp(m Message) {
	if c.role != Leader {
		return
	}
	c.heard[m.From] = true
	if m.Reject {
		c.next[m.From] = max(c.match[m.From]+1, min(m.Index+1, c.next[m.From]-1))
		c.sendAppend(m.From)
		return
	}
	if m.Index > c.match[m.From] {
		c.match[m.From] = m.Index
		if c.advance() {
			c.broadcast() // tell everybody at once that it is final
		}
	}
	c.next[m.From] = max(c.next[m.From], c.match[m.From]+1)
	if c.match[m.From] < c.Last() && c.next[m.From] <= c.Last() {
		c.sendAppend(m.From)
	}
}

// advance commits what a majority holds. Only entries of the current term
// count directly; earlier ones become final along with them (Raft, 5.4.2).
func (c *Core) advance() bool {
	c.match[c.id] = c.Last()
	sorted := slices.Clone(c.match[1:])
	slices.Sort(sorted)
	held := sorted[c.n-c.quorum()]
	if held <= c.commit || c.termAt(held) != c.term {
		return false
	}
	c.commit = held
	return true
}

func (c *Core) appendLocal(e Entry) {
	if c.err = c.store.Append(c.Last(), []Entry{e}); c.err != nil {
		return
	}
	c.log = append(c.log, e)
	c.advance()
}

func (c *Core) broadcast() {
	c.sinceBeat = 0
	for id := 1; id <= c.n; id++ {
		if id != c.id {
			c.sendAppend(id)
		}
	}
}

func (c *Core) sendAppend(to int) {
	if c.err != nil {
		return
	}
	prev := c.next[to] - 1
	batch := c.log[prev:min(c.Last(), prev+maxBatch)]
	c.send(Message{Kind: Append, To: to, Term: c.term, Index: prev, LogTerm: c.termAt(prev), Entries: slices.Clone(batch), Commit: c.commit})
}

func (c *Core) saveVote() {
	if err := c.store.SaveVote(c.term, c.votedFor); err != nil {
		c.err = err
	}
}
