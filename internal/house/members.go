package house

import (
	"fmt"
	"strings"
	"time"
)

// Member is a seat in the House. Which device gets which seat is settled once,
// when the House first convenes.
type Member struct {
	Name   string `json:"name"`  // on the order paper
	Short  string `json:"short"` // on the seat
	Creed  string `json:"creed"` // what they want
	decide func(Facts) (Vote, string)
}

// Facts is everything a member may consider.
type Facts struct {
	On         bool          // the motion asks for light
	Signatures int           // how many times the switch was pressed
	Hour       int           // on the member's own clock
	Gap        time.Duration // since the previous motion was decided; negative if there was none
	Burning    time.Duration // how long the lamp has been on
	Last       *Result
}

const (
	Moths = 1 + iota
	Bill
	Procedure
	Sleep
	Opposition
)

var Members = map[int]Member{
	Moths: {"The Member for Moths", "Moths", "Light. Always light.", func(f Facts) (Vote, string) {
		if f.On {
			return Aye, pick(f, "Light, Speaker. My constituents have been circling a dark bulb for hours.",
				"I speak for forty thousand moths, and every one of them is facing the lamp.",
				"The lamp is warm. The lamp is good. I have no further argument and I need none.")
		}
		return No, pick(f, "Darkness? I have constituents mid-flight, Speaker.",
			"They will hit the window. Think of the window.",
			"Turn it off and you will hear forty thousand tiny disappointments.")
	}},
	Bill: {"The Member for the Electricity Bill", "Electricity Bill", "Somebody is paying for this.", func(f Facts) (Vote, string) {
		if !f.On {
			return Aye, fmt.Sprintf("The lamp has burned for %s, Speaker, and nobody has read a single page by it.", spell(f.Burning))
		}
		if f.Signatures >= 3 {
			return Aye, fmt.Sprintf("%d signatures. Very well, but I want it noted that I noted it.", f.Signatures)
		}
		return No, pick(f, "Has the Member considered sitting near a window?",
			"One signature. I have seen more demand for a cold bath.",
			"I have the meter reading here, and I will read all of it.")
	}},
	Procedure: {"The Member for Procedure", "Procedure", "There is a form for that.", func(f Facts) (Vote, string) {
		if f.Gap >= 0 && f.Gap < time.Minute && f.Signatures < 5 {
			return No, fmt.Sprintf("Point of order. This House decided the matter %s ago. The motion is vexatious.", spell(f.Gap))
		}
		if f.Signatures >= 5 {
			return Aye, fmt.Sprintf("%d signatures is a petition under the rules, and the rules are the only thing I love.", f.Signatures)
		}
		return Aye, pick(f, "The motion is in order. I have checked it twice and enjoyed it both times.",
			"Correctly tabled, correctly worded, correctly dull. Aye.",
			"I find no fault with the paperwork, which is the highest praise I have.")
	}},
	Sleep: {"The Member for Sleep", "Sleep", "Some of us have a morning.", func(f Facts) (Vote, string) {
		if !Night(f.Hour) {
			return Abstain, pick(f, "Zzz.", "Zzzz. Five more minutes, Speaker. Zzz.", "Zz. Aye. No. What was the question. Zzz.")
		}
		if !f.On {
			return Aye, "At last. A motion I can support with my eyes closed."
		}
		if f.Signatures >= 8 {
			return Abstain, fmt.Sprintf("%d of you are awake at this hour? I give up. I will put a pillow on my face.", f.Signatures)
		}
		return No, fmt.Sprintf("It is %s, Speaker. Decent lamps are asleep.", clock(f.Hour))
	}},
	Opposition: {"The Leader of the Opposition", "Opposition", "Whatever it is, no.", func(f Facts) (Vote, string) {
		switch {
		case f.Signatures >= 12:
			return Abstain, fmt.Sprintf("With %d signatures against me I shall be washing my hair during the vote.", f.Signatures)
		case f.Last == nil:
			return No, "I have not read the motion and I oppose it."
		case f.Last.Passed:
			return No, "This House passed the last motion. Look where that got us. No."
		}
		return Aye, "The House threw out the last motion. The House was wrong. I now support this one."
	}},
}

// Night is when the Member for Sleep is awake to object.
func Night(hour int) bool { return hour >= 22 || hour < 6 }

// Speech is what a member says and Ballot how they vote. The petition may grow
// between the two, so a member can vote against their own speech.
func Speech(seat int, f Facts) string { _, s := Members[seat].decide(f); return s }
func Ballot(seat int, f Facts) Vote   { v, _ := Members[seat].decide(f); return v }

// FactsFor collects what a member knows about the open motion.
func FactsFor(s *State, now time.Time) Facts {
	f := Facts{On: s.Motion.On, Signatures: s.Motion.Signatures, Hour: now.Hour(), Gap: -1, Last: s.Last}
	if s.Last != nil {
		f.Gap = max(0, time.Duration(s.Motion.At-s.Last.Closed)*time.Millisecond)
	}
	if s.Lamp {
		f.Burning = max(0, now.Sub(time.UnixMilli(s.Since)))
	}
	return f
}

func pick(f Facts, lines ...string) string {
	n := 0
	if f.Last != nil {
		n = f.Last.ID
	}
	return lines[n%len(lines)]
}

func spell(d time.Duration) string {
	switch s := int(d.Seconds()); {
	case s < 2:
		return "one second"
	case s < 120:
		return fmt.Sprintf("%d seconds", s)
	case s < 7200:
		return fmt.Sprintf("%d minutes", s/60)
	default:
		return fmt.Sprintf("%d hours", s/3600)
	}
}

func clock(hour int) string {
	return strings.ToLower(time.Date(2000, 1, 1, hour, 0, 0, 0, time.UTC).Format("3 PM"))
}
