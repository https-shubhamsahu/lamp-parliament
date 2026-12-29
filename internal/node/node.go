// Package node is one device of the fleet: it finds the others, takes a seat,
// keeps the minutes and speaks for its member.
package node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/https-shubhamsahu/lamp-parliament/internal/house"
	"github.com/https-shubhamsahu/lamp-parliament/internal/raft"
)

const (
	tick       = 100 * time.Millisecond
	nagEvery   = 700 * time.Millisecond // repeat a speech or vote until it is in the minutes
	keepOnShow = 80                     // minutes sent to screens
)

type Config struct {
	House    string
	Seats    int
	Port     int
	Dir      string
	Debate   time.Duration
	Version  string
	Beacons  []string // send beacons here instead of to the whole network (preview)
	Location *time.Location
}

// View is everything a screen needs.
type View struct {
	House    string               `json:"house"`
	Version  string               `json:"version"`
	ID       string               `json:"id"`
	Port     int                  `json:"port"`
	Seats    int                  `json:"seats"`
	Phase    string               `json:"phase"` // gathering, gallery, sitting
	Heard    int                  `json:"heard"` // devices in earshot, this one included
	Me       int                  `json:"me"`    // my seat, 0 without one
	Speaker  int                  `json:"speaker"`
	Quorum   int                  `json:"quorum"`
	Present  map[int]string       `json:"present"` // seat -> version it runs
	Unread   uint64               `json:"unread"`  // minutes this member still has to read
	State    house.State          `json:"state"`
	Minutes  []house.Record       `json:"minutes"`
	DebateMS int64                `json:"debateMs"`
	LeftMS   int64                `json:"leftMs"` // until the vote
	Night    bool                 `json:"night"`  // by the clock of the House
	Members  map[int]house.Member `json:"members"`
}

type envelope struct {
	Plan     string         `json:"plan"` // which seating plan the sender follows
	From     int            `json:"from"`
	Messages []raft.Message `json:"messages,omitempty"`
	Records  []house.Record `json:"records,omitempty"` // for the Speaker to write down
	Presses  int            `json:"presses,omitempty"`
}

type letter struct {
	to   string // host:port
	body envelope
}

type Node struct {
	pulse   atomic.Int64 // when the loop last ran, unix ms
	cfg     Config
	id      string
	web     http.Handler
	inbox   chan envelope
	heard   chan peer
	presses chan struct{}

	mu      sync.Mutex
	view    View
	changed chan struct{} // closed when view changes
	guide   string        // a member's address, for a device in the gallery

	// Everything below belongs to the loop.
	peers    map[string]*peer
	plan     convene
	planKey  string
	seat     int
	core     *raft.Core
	store    *store
	state    house.State
	minutes  []house.Record
	posts    map[int]chan letter
	opened   time.Time // when this device heard about the open motion
	nagged   time.Time
	tabled   time.Time // when this Speaker last tabled a motion that is not in the minutes yet
	divided  time.Time // when this device saw the debate end
	closing  time.Time
	unsigned int // signatures not yet written down
	newest   uint64
	lastView []byte
}

func New(cfg Config, web http.Handler) (*Node, error) {
	id, err := identity(cfg.Dir)
	if err != nil {
		return nil, err
	}
	n := &Node{cfg: cfg, id: id, web: web, inbox: make(chan envelope, 256), heard: make(chan peer, 64), presses: make(chan struct{}, 64),
		changed: make(chan struct{}), peers: map[string]*peer{}, posts: map[int]chan letter{}}
	n.plan = convene{me: id, seats: cfg.Seats}
	if err := readJSON(filepath.Join(cfg.Dir, "seats.json"), &n.plan.roster); err != nil {
		return nil, err
	}
	if r := n.plan.roster; r != nil && len(r) != cfg.Seats {
		return nil, fmt.Errorf("this device sits in a House of %d seats, but SEATS is %d; delete its volume to start a new House", len(r), cfg.Seats)
	}
	return n, nil
}

// Run serves until ctx ends or the disk fails.
func (n *Node) Run(ctx context.Context) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{Port: n.cfg.Port})
	if err != nil {
		return err
	}
	defer udp.Close()
	tcp, err := net.Listen("tcp", fmt.Sprintf(":%d", n.cfg.Port))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: n.routes(), ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	defer srv.Close()
	go func() { stop(srv.Serve(tcp)) }()
	go n.listen(udp)
	if n.plan.roster != nil {
		if err := n.sitDown(ctx); err != nil {
			return err
		}
	}
	defer func() {
		if n.store != nil {
			n.store.Close()
		}
	}()
	beat, call := time.NewTicker(tick), time.NewTicker(beaconEvery)
	defer beat.Stop()
	defer call.Stop()
	n.shout(udp)
	for {
		now := time.Now()
		select {
		case <-ctx.Done():
			if err := context.Cause(ctx); !errors.Is(err, context.Canceled) {
				return err
			}
			return nil
		case <-call.C:
			n.shout(udp)
		case p := <-n.heard:
			n.peers[p.ID] = &p
			if n.plan.look(n.peers, now) {
				if err := writeJSON(filepath.Join(n.cfg.Dir, "seats.json"), n.plan.roster); err != nil {
					return err
				}
				if err := n.sitDown(ctx); err != nil {
					return err
				}
				n.shout(udp)
			}
		case e := <-n.inbox:
			n.receive(e, now)
		case <-n.presses:
			n.press(1, now)
		case <-beat.C:
			if n.core != nil {
				n.core.Tick()
			} else if n.plan.look(n.peers, now) { // the settling time can end without a new beacon
				if err := writeJSON(filepath.Join(n.cfg.Dir, "seats.json"), n.plan.roster); err != nil {
					return err
				}
				if err := n.sitDown(ctx); err != nil {
					return err
				}
				n.shout(udp)
			}
			n.attend(now)
		}
		if n.core != nil {
			n.read(now)
			n.deliver()
			if err := n.core.Err(); err != nil {
				return fmt.Errorf("cannot keep the minutes: %w", err)
			}
		}
		n.show(now)
		n.pulse.Store(now.UnixMilli())
	}
}

// sitDown opens the minutes and joins the House.
func (n *Node) sitDown(ctx context.Context) error {
	for i, id := range n.plan.roster {
		if id == n.id {
			n.seat = i + 1
		}
	}
	h := fnv.New64a()
	io.WriteString(h, n.cfg.House+"|"+strings.Join(n.plan.roster, "|"))
	n.planKey = fmt.Sprintf("%x", h.Sum64())
	st, vote, entries, err := openStore(n.cfg.Dir)
	if err != nil {
		return err
	}
	n.store = st
	hello := func() json.RawMessage {
		return house.Record{Kind: "speaker", Seat: n.seat, At: time.Now().UnixMilli()}.JSON()
	}
	n.core = raft.New(n.seat, n.cfg.Seats, vote.Term, vote.For, entries, hello, st, rand.Uint64())
	for seat := 1; seat <= n.cfg.Seats; seat++ {
		if seat != n.seat {
			n.posts[seat] = make(chan letter, 32)
			go n.post(ctx, n.posts[seat])
		}
	}
	log.Printf("seat %d of %d: %s, %d minutes on file", n.seat, n.cfg.Seats, house.Members[n.seat].Name, len(entries))
	return nil
}

func (n *Node) shout(udp *net.UDPConn) {
	shout(udp, beacon{n.cfg.House, n.cfg.Seats, n.id, n.cfg.Port, n.cfg.Version, n.plan.roster}, n.cfg.Port, n.cfg.Beacons)
}

func (n *Node) listen(udp *net.UDPConn) {
	buf := make([]byte, 2048)
	for {
		size, from, err := udp.ReadFromUDP(buf)
		if err != nil {
			return
		}
		var b beacon
		if json.Unmarshal(buf[:size], &b) != nil || b.House != n.cfg.House || b.ID == n.id || b.ID == "" {
			continue
		}
		select {
		case n.heard <- peer{b, net.JoinHostPort(from.IP.String(), fmt.Sprint(b.Port)), time.Now()}:
		default:
		}
	}
}

func (n *Node) receive(e envelope, now time.Time) {
	if n.core == nil || e.Plan != n.planKey {
		return
	}
	for _, m := range e.Messages {
		if m.From != e.From {
			continue
		}
		if m.Kind == raft.Append {
			n.newest = max(n.newest, m.Commit)
		}
		n.core.Step(m)
	}
	for _, r := range e.Records {
		n.write(r, e.From)
	}
	if e.Presses > 0 {
		n.press(e.Presses, now)
	}
}

// write puts a member's speech or vote in the minutes. Members speak only for themselves.
func (n *Node) write(r house.Record, from int) {
	if n.core.Role() != raft.Leader || r.Seat != from || (r.Kind != "speech" && r.Kind != "vote") {
		return
	}
	n.propose(r)
}

func (n *Node) propose(r house.Record) {
	r.At = time.Now().UnixMilli()
	n.core.Propose(r.JSON())
}

// press handles the switch. Only the Speaker acts on it; others pass it on.
func (n *Node) press(count int, now time.Time) {
	if n.core == nil || n.core.Leader() == 0 {
		return
	}
	if n.core.Role() != raft.Leader {
		n.mail(n.core.Leader(), envelope{Presses: count})
		return
	}
	if n.state.Motion == nil && now.Sub(n.tabled) > 5*time.Second {
		n.tabled = now
		n.propose(house.Record{Kind: "motion"})
		count--
	}
	n.unsigned += count
}

// attend does what a member does while sitting: speak when it is its turn,
// vote when the debate is over and, in the chair, read out the result.
func (n *Node) attend(now time.Time) {
	if n.core == nil || n.core.Leader() == 0 || n.state.Motion == nil {
		return
	}
	m, leads := n.state.Motion, n.core.Role() == raft.Leader
	if !leads {
		n.unsigned = 0
	}
	if leads && n.unsigned > 0 {
		n.propose(house.Record{Kind: "petition", Motion: m.ID, Count: n.unsigned})
		n.unsigned = 0
	}
	open := now.Sub(n.opened)
	// A device that restarted during the debate is behind with its own clock,
	// so the first vote in the minutes ends the debate for everybody.
	if n.divided.IsZero() && (open >= n.cfg.Debate || len(m.Votes) > 0) {
		n.divided = now
	}
	voting := !n.divided.IsZero()
	turn := time.Duration((n.seat+m.ID)%n.cfg.Seats) * (n.cfg.Debate * 3 / 4) / time.Duration(n.cfg.Seats)
	if now.Sub(n.nagged) >= nagEvery {
		f := house.FactsFor(&n.state, now.In(n.cfg.Location))
		_, spoke := m.Speeches[n.seat]
		_, voted := m.Votes[n.seat]
		var r house.Record
		switch {
		case !voted && voting:
			r = house.Record{Kind: "vote", Motion: m.ID, Seat: n.seat, Vote: house.Ballot(n.seat, f)}
		case !spoke && open >= n.cfg.Debate/12+turn:
			r = house.Record{Kind: "speech", Motion: m.ID, Seat: n.seat, Text: house.Speech(n.seat, f)}
		}
		if r.Kind != "" {
			n.nagged = now
			if leads {
				n.propose(r)
			} else {
				n.mail(n.core.Leader(), envelope{Records: []house.Record{r}})
			}
		}
	}
	if !leads || !voting || now.Sub(n.closing) < 2*time.Second {
		return
	}
	for seat := range n.present(now) {
		if _, voted := m.Votes[seat]; !voted && now.Sub(n.divided) < 3*time.Second {
			return // wait a little for slow members, not for ever
		}
	}
	n.closing = now
	n.propose(house.Record{Kind: "act", Motion: m.ID})
}

// read applies what has become final.
func (n *Node) read(now time.Time) {
	_, entries := n.core.Committed()
	for _, e := range entries {
		var r house.Record
		if err := json.Unmarshal(e.Data, &r); err != nil {
			log.Printf("unreadable line in the minutes: %v", err) // the same on every member, so skipping is safe
			continue
		}
		before := n.state.Motion
		if !n.state.Apply(r) {
			continue
		}
		switch r.Kind {
		case "motion":
			n.opened, n.tabled, n.divided, n.closing, n.nagged = now, time.Time{}, time.Time{}, time.Time{}, time.Time{}
		case "act":
			r.On, r.Text = n.state.Last.Passed, fmt.Sprintf("%d to %d", n.state.Last.Ayes, n.state.Last.Noes)
			n.unsigned = 0
		}
		if r.Motion == 0 && before == nil && n.state.Motion != nil {
			r.Motion, r.On = n.state.Motion.ID, n.state.Motion.On
		}
		n.minutes = append(n.minutes, r)
		if len(n.minutes) > 2*keepOnShow {
			n.minutes = append([]house.Record(nil), n.minutes[len(n.minutes)-keepOnShow:]...)
		}
	}
}

// deliver posts what the consensus core wants sent.
func (n *Node) deliver() {
	out := map[int][]raft.Message{}
	for _, m := range n.core.Out {
		out[m.To] = append(out[m.To], m)
	}
	n.core.Out = nil
	for to, ms := range out {
		n.mail(to, envelope{Messages: ms})
	}
}

func (n *Node) mail(to int, e envelope) {
	p := n.peers[n.plan.roster[to-1]]
	if p == nil {
		return
	}
	e.Plan, e.From = n.planKey, n.seat
	select {
	case n.posts[to] <- letter{p.addr, e}:
	default: // a slow member loses mail; consensus sends it again
	}
}

func (n *Node) present(now time.Time) map[int]string {
	out := map[int]string{}
	for i, id := range n.plan.roster {
		if id == n.id {
			out[i+1] = n.cfg.Version
		} else if p := n.peers[id]; p != nil && now.Sub(p.seen) <= absentAfter {
			out[i+1] = p.Version
		}
	}
	return out
}

// show publishes the current view if anything changed.
func (n *Node) show(now time.Time) {
	v := View{House: n.cfg.House, Version: n.cfg.Version, ID: n.id, Port: n.cfg.Port, Seats: n.cfg.Seats, Quorum: n.cfg.Seats/2 + 1, Phase: "gathering", Heard: 1,
		DebateMS: n.cfg.Debate.Milliseconds(), State: n.state, Minutes: n.minutes, Me: n.seat, Members: house.Members, Night: house.Night(now.In(n.cfg.Location).Hour())}
	guide := ""
	for _, p := range n.peers {
		if now.Sub(p.seen) <= absentAfter {
			v.Heard++
			if p.Roster != nil {
				guide = p.addr
			}
		}
	}
	if n.core != nil {
		v.Phase, v.Speaker, v.Present = "sitting", n.core.Leader(), n.present(now)
		if n.newest > n.core.Commit() {
			v.Unread = n.newest - n.core.Commit()
		}
		if n.state.Motion != nil && n.divided.IsZero() {
			v.LeftMS = max(0, (n.cfg.Debate - now.Sub(n.opened)).Round(500*time.Millisecond).Milliseconds())
		}
	} else if n.plan.full(n.peers, now) {
		v.Phase = "gallery"
	}
	if len(v.Minutes) > keepOnShow {
		v.Minutes = v.Minutes[len(v.Minutes)-keepOnShow:]
	}
	raw, _ := json.Marshal(v)
	if bytes.Equal(raw, n.lastView) {
		return
	}
	n.lastView = raw
	var own View // a copy that shares nothing with the loop
	json.Unmarshal(raw, &own)
	n.mu.Lock()
	n.view, n.guide = own, guide
	close(n.changed)
	n.changed = make(chan struct{})
	n.mu.Unlock()
}

// Watch returns the current view and a channel that closes when it is outdated.
func (n *Node) Watch() (View, <-chan struct{}) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.view, n.changed
}
