package node

import (
	"encoding/json"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	beaconEvery = time.Second
	absentAfter = 3500 * time.Millisecond
	settleFor   = 3 * time.Second
)

// beacon is what every device shouts on the local network once a second.
type beacon struct {
	House   string   `json:"house"`
	Seats   int      `json:"seats"`
	ID      string   `json:"id"`
	Port    int      `json:"port"`
	Version string   `json:"version"`
	Roster  []string `json:"roster,omitempty"` // seat order, once the House has convened
}

type peer struct {
	beacon
	addr string // host:port of its web server
	seen time.Time
}

// convene decides who sits where. The rule: when enough devices without a seat
// have been in earshot for a few seconds, the one with the lowest id writes
// the seating plan, and everybody named in it adopts it. A device adopts one
// plan in its life, so a second plan can never take members from the first.
type convene struct {
	me     string
	seats  int
	roster []string
	crowd  string // the candidates last time we looked
	since  time.Time
}

// look returns true when the seating plan was just settled.
func (c *convene) look(peers map[string]*peer, now time.Time) bool {
	if c.roster != nil {
		return false
	}
	waiting := []string{c.me}
	for id, p := range peers {
		switch {
		case now.Sub(p.seen) > absentAfter || p.Seats != c.seats:
		case p.Roster == nil:
			waiting = append(waiting, id)
		case slices.Contains(p.Roster, c.me):
			c.roster = p.Roster
			return true
		}
	}
	slices.Sort(waiting)
	if crowd := strings.Join(waiting, " "); crowd != c.crowd {
		c.crowd, c.since = crowd, now
	}
	if len(waiting) < c.seats || waiting[0] != c.me || now.Sub(c.since) < settleFor {
		return false
	}
	c.roster = waiting[:c.seats]
	return true
}

// full reports whether another House of this name has no seat for us.
func (c *convene) full(peers map[string]*peer, now time.Time) bool {
	for _, p := range peers {
		if c.roster == nil && p.Roster != nil && !slices.Contains(p.Roster, c.me) && now.Sub(p.seen) <= absentAfter {
			return true
		}
	}
	return false
}

// shout sends a beacon to every network this device is on.
func shout(conn *net.UDPConn, b beacon, port int, only []string) {
	raw, _ := json.Marshal(b)
	targets := only
	if targets == nil {
		targets = broadcasts()
	}
	for _, t := range targets {
		host, p := t, port
		if ap, err := netip.ParseAddrPort(t); err == nil {
			host, p = ap.Addr().String(), int(ap.Port())
		}
		conn.WriteToUDP(raw, &net.UDPAddr{IP: net.ParseIP(host), Port: p}) // a lost beacon is repeated in a second
	}
}

func broadcasts() []string {
	var out []string
	faces, _ := net.Interfaces()
	for _, f := range faces {
		if f.Flags&net.FlagUp == 0 || f.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := f.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil {
				continue
			}
			ip, mask := slices.Clone(n.IP.To4()), n.Mask[len(n.Mask)-4:]
			for i := range ip {
				ip[i] |= ^mask[i]
			}
			out = append(out, ip.String())
		}
	}
	return out
}
