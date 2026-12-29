package main

import (
	"strings"
	"testing"

	"github.com/https-shubhamsahu/lamp-parliament/internal/house"
	"github.com/https-shubhamsahu/lamp-parliament/internal/node"
)

// Monitors come in every size, so no size and no state may break the drawing.
func TestPaintFitsEveryScreen(t *testing.T) {
	last := &house.Result{Motion: house.Motion{ID: 1, On: true, Votes: map[int]house.Vote{1: house.Aye}}, Passed: true}
	views := []node.View{
		{},
		{Phase: "gathering", Heard: 1, Seats: 3},
		{Phase: "gallery"},
		{Phase: "sitting", Me: 1, Seats: 3, Quorum: 2, Members: house.Members},
		{Phase: "sitting", Me: 1, Speaker: 1, Members: house.Members, State: house.State{Lamp: true, Last: last}},
		{Phase: "sitting", Me: 5, Speaker: 1, Members: house.Members, LeftMS: 9000, State: house.State{Motion: &house.Motion{Speeches: map[int]string{5: house.Speech(5, house.Facts{})}}}},
	}
	for _, size := range [][2]int{{1, 1}, {9, 2}, {40, 12}, {80, 25}, {150, 36}, {160, 50}, {240, 67}, {480, 135}} {
		for i, v := range views {
			if got := strings.Count(paint(v, size[0], size[1]), "\r\n"); got != size[1]-1 {
				t.Errorf("view %d at %v: %d rows", i, size, got)
			}
		}
	}
}
