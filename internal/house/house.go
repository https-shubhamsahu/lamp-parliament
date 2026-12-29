// Package house holds the rules of the Lamp Parliament. State is built only
// from the minutes, so every member who has read the same minutes agrees on
// the lamp, the open motion and the last result.
package house

import "encoding/json"

type Vote string

const (
	Aye     Vote = "aye"
	No      Vote = "no"
	Abstain Vote = "abstain"
)

// Record is one line of the minutes.
type Record struct {
	Kind   string `json:"kind"`             // speaker, motion, petition, speech, vote, act
	At     int64  `json:"at"`               // unix ms, by the clock of whoever wrote it
	Motion int    `json:"motion,omitempty"` // which motion this belongs to
	Seat   int    `json:"seat,omitempty"`   // who is speaking, voting or in the chair
	On     bool   `json:"on,omitempty"`     // motion: the lamp state asked for
	Count  int    `json:"count,omitempty"`  // petition: new signatures
	Vote   Vote   `json:"vote,omitempty"`
	Text   string `json:"text,omitempty"`
}

func (r Record) JSON() json.RawMessage {
	b, _ := json.Marshal(r)
	return b
}

// Motion is a pressed switch that has not been decided yet.
type Motion struct {
	ID         int            `json:"id"`
	On         bool           `json:"on"`
	At         int64          `json:"at"`
	Signatures int            `json:"signatures"`
	Speeches   map[int]string `json:"speeches"`
	Votes      map[int]Vote   `json:"votes"`
}

// Result is a decided motion.
type Result struct {
	Motion
	Passed bool  `json:"passed"`
	Ayes   int   `json:"ayes"`
	Noes   int   `json:"noes"`
	Closed int64 `json:"closed"`
}

type State struct {
	Lamp    bool    `json:"lamp"`
	Since   int64   `json:"since"` // when the lamp last changed
	Speaker int     `json:"speaker"`
	Motion  *Motion `json:"motion"`
	Last    *Result `json:"last"`
	Motions int     `json:"motions"`
	Passed  int     `json:"passed"`
}

// Apply reads one line of the minutes. It returns false for lines that no
// longer mean anything, such as a vote that arrived after the result.
func (s *State) Apply(r Record) bool {
	m := s.Motion
	switch r.Kind {
	case "speaker":
		s.Speaker = r.Seat
		return true
	case "motion":
		if m != nil {
			return false
		}
		s.Motions++
		s.Motion = &Motion{ID: s.Motions, On: !s.Lamp, At: r.At, Signatures: 1, Speeches: map[int]string{}, Votes: map[int]Vote{}}
		return true
	}
	if m == nil || r.Motion != m.ID {
		return false
	}
	switch r.Kind {
	case "petition":
		m.Signatures += r.Count
	case "speech":
		if _, spoke := m.Speeches[r.Seat]; spoke {
			return false
		}
		m.Speeches[r.Seat] = r.Text
	case "vote":
		if _, voted := m.Votes[r.Seat]; voted {
			return false
		}
		m.Votes[r.Seat] = r.Vote
	case "act":
		res := Result{Motion: *m, Closed: r.At}
		for _, v := range m.Votes {
			switch v {
			case Aye:
				res.Ayes++
			case No:
				res.Noes++
			}
		}
		// A tie keeps things as they are, as Speaker Denison ruled in 1867.
		if res.Passed = res.Ayes > res.Noes; res.Passed {
			s.Lamp, s.Since = m.On, r.At
			s.Passed++
		}
		s.Last, s.Motion = &res, nil
	default:
		return false
	}
	return true
}
