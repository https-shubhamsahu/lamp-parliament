package house

import (
	"reflect"
	"testing"
	"time"
)

// sit runs one whole motion through the House and returns the result.
func sit(s *State, seats, extraSignatures int, now time.Time) Result {
	s.Apply(Record{Kind: "motion", At: now.UnixMilli()})
	id := s.Motion.ID
	if extraSignatures > 0 {
		s.Apply(Record{Kind: "petition", Motion: id, Count: extraSignatures})
	}
	for seat := 1; seat <= seats; seat++ {
		f := FactsFor(s, now)
		s.Apply(Record{Kind: "speech", Motion: id, Seat: seat, Text: Speech(seat, f)})
		s.Apply(Record{Kind: "vote", Motion: id, Seat: seat, Vote: Ballot(seat, f)})
	}
	s.Apply(Record{Kind: "act", Motion: id, At: now.UnixMilli()})
	return *s.Last
}

func TestAnEveningInTheHouse(t *testing.T) {
	evening := time.Date(2026, 12, 30, 19, 0, 0, 0, time.UTC)
	steps := []struct {
		name       string
		seats      int
		after      time.Duration
		signatures int
		passed     bool
		ayes, noes int
	}{
		{"three seats: first press gets light", 3, 0, 0, true, 2, 1},
		{"changing your mind at once is vexatious", 3, 10 * time.Second, 0, false, 1, 2},
		{"unless five people sign", 3, 20 * time.Second, 4, true, 2, 1},
		{"five seats: a tie keeps the lamp off", 5, 0, 0, false, 2, 2},
		{"three signatures move the Bill", 5, 5 * time.Minute, 2, true, 4, 0},
	}
	s := &State{}
	for _, c := range steps {
		if c.after == 0 {
			s = &State{}
		}
		before := s.Lamp
		got := sit(s, c.seats, c.signatures, evening.Add(c.after))
		if got.Passed != c.passed || got.Ayes != c.ayes || got.Noes != c.noes {
			t.Errorf("%s: got passed=%v %d-%d, want %v %d-%d", c.name, got.Passed, got.Ayes, got.Noes, c.passed, c.ayes, c.noes)
		}
		if s.Lamp != (before != c.passed) {
			t.Errorf("%s: lamp is %v", c.name, s.Lamp)
		}
	}
}

func TestSleepWakesAtNight(t *testing.T) {
	for hour, want := range map[int]Vote{12: Abstain, 21: Abstain, 22: No, 3: No, 6: Abstain} {
		if got := Ballot(Sleep, Facts{On: true, Signatures: 1, Hour: hour}); got != want {
			t.Errorf("%d:00: got %s, want %s", hour, got, want)
		}
	}
}

func TestLateAndRepeatedLinesChangeNothing(t *testing.T) {
	s := &State{}
	s.Apply(Record{Kind: "motion"})
	s.Apply(Record{Kind: "vote", Motion: 1, Seat: 1, Vote: Aye})
	for _, r := range []Record{
		{Kind: "motion"}, // one motion at a time
		{Kind: "vote", Motion: 1, Seat: 1, Vote: No}, // second vote
		{Kind: "vote", Motion: 7, Seat: 2, Vote: No}, // another motion
		{Kind: "act", Motion: 7},                     // another motion
		{Kind: "nonsense", Motion: 1},                // unknown line
	} {
		if s.Apply(r) {
			t.Errorf("accepted %+v", r)
		}
	}
	s.Apply(Record{Kind: "act", Motion: 1})
	if !s.Lamp || s.Apply(Record{Kind: "vote", Motion: 1, Seat: 2, Vote: No}) || s.Apply(Record{Kind: "act", Motion: 1}) {
		t.Error("the result changed after it was read out")
	}
}

func TestSameMinutesSameHouse(t *testing.T) {
	var minutes []Record
	a := &State{}
	now := time.Date(2026, 12, 30, 23, 0, 0, 0, time.UTC)
	for i := range 40 {
		rs := []Record{{Kind: "speaker", Seat: 1 + i%5}, {Kind: "motion", At: now.UnixMilli()}, {Kind: "petition", Motion: a.Motions + 1, Count: i % 14}}
		for _, r := range rs {
			a.Apply(r)
		}
		for seat := 5; seat >= 1; seat-- {
			rs = append(rs, Record{Kind: "vote", Motion: a.Motion.ID, Seat: seat, Vote: Ballot(seat, FactsFor(a, now))})
			a.Apply(rs[len(rs)-1])
		}
		rs = append(rs, Record{Kind: "act", Motion: a.Motion.ID, At: now.UnixMilli()})
		a.Apply(rs[len(rs)-1])
		minutes = append(minutes, rs...)
		now = now.Add(47 * time.Minute)
	}
	b := &State{}
	for _, r := range minutes {
		b.Apply(r)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("read the same minutes, got different houses:\n%+v\n%+v", a, b)
	}
	if a.Passed == 0 || a.Passed == a.Motions {
		t.Fatalf("%d of %d motions passed; the House should be able to go either way", a.Passed, a.Motions)
	}
}
