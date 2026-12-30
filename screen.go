package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/https-shubhamsahu/lamp-parliament/internal/house"
	"github.com/https-shubhamsahu/lamp-parliament/internal/node"
	"github.com/https-shubhamsahu/lamp-parliament/web"
)

// screen draws this device's member on the monitor plugged into it, if there
// is one. Standard output goes to the logs, so the terminal is opened for it.
//
// It draws once a second even when nothing changed: Admiral clears the
// terminal and can cut off open files while it hands the screen over.
func screen(ctx context.Context, n *node.Node) {
	for ctx.Err() == nil {
		tty, err := terminal()
		if err == nil {
			for w, h := size(tty); w > 0 && err == nil && ctx.Err() == nil; w, h = size(tty) {
				v, changed := n.Watch()
				_, err = tty.WriteString(paint(v, w, h))
				select {
				case <-changed:
					time.Sleep(50 * time.Millisecond) // several changes, one drawing
				case <-time.After(time.Second):
				case <-ctx.Done():
					tty.WriteString("\x1b]R\x1b[0m\x1b[2J\x1b[H\x1b[?25h") // give the terminal back as it was
				}
			}
			tty.Close()
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// terminal opens the monitor's terminal, or whatever standard input is.
//
// Admiral keeps terminal 3 for the app and its own status page on 2, but
// connects the app to /dev/console. That is the terminal in front at the moment
// it is opened: still Admiral's when the app is quicker than the switch, and
// then the monitor stays blank.
func terminal() (*os.File, error) {
	if in, _ := os.Readlink("/proc/self/fd/0"); in == "/dev/console" {
		if f, err := os.OpenFile("/dev/tty3", os.O_WRONLY|syscall.O_NOCTTY, 0); err == nil {
			return f, nil
		}
	}
	return os.OpenFile("/proc/self/fd/0", os.O_WRONLY, 0)
}

// size is in characters. It is 0 when f is not a terminal.
func size(f *os.File) (w, h int) {
	var s struct{ rows, cols, x, y uint16 }
	syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&s)))
	return int(s.cols), int(s.rows)
}

// The console has 16 colours, but which ones is up to us. Number 0 is the
// room, so turning the lamp on is a single change.
const (
	room  = 0
	green = 2
	white = 7
	ink   = 8
)

// Behind a character only the first eight colours are possible. These are the
// closest of them for the other eight.
var behind = [16]uint8{0, 1, 2, 3, 4, 5, 6, 7, 4, 1, 4, 7, 6, 6, 2, 5}

// canvas is a picture with two square pixels to each character, and text on top.
type canvas struct {
	w, h int // in characters
	px   []uint8
	text []byte // 0: show the pixels
}

func paint(v node.View, w, h int) string {
	c := &canvas{w: w, h: h, px: make([]uint8, w*h*2), text: make([]byte, w*h)}
	pen, light := uint8(white), "12251d"
	if v.State.Lamp {
		pen, light = ink, "f7dc94"
	}
	big, words := summary(v)

	left, width, k := 4, w-8, 0
	if v.Me > 0 && w >= 150 && h >= 36 {
		k = min((w-70)/64, (h-4)/32) // whole pixels only
		picture := (v.Me - 1) * 2
		if v.Speaker == v.Me {
			picture++
		}
		at := max(4, (w-64*k-86)/2)
		c.member(picture, at, h-1-32*k, k)
		left = at + 64*k + 8
		width = w - left - 3
	}
	lines := []string{}
	for _, s := range words {
		lines = append(lines, wrap(s, min(width, 64))...)
	}
	titles := wrapHeadline(big, width)
	tall := len(titles)*11 + 1 + len(lines)
	if tall > h-2 {
		titles, tall = nil, len(lines)
	}
	y := max(0, (h-1-tall)/2)
	for _, t := range titles {
		c.headline(t, left, y*2, pen)
		y += 11
	}
	for i, l := range lines {
		c.write(l, left, y+i+1)
	}

	foot := fmt.Sprintf(" Lamp Parliament %s on device %s. Open port %d of this device in a browser.", v.Version, v.ID, v.Port)
	return "\x1b[?25l" + palette(light) + c.String(pen) + "\x1b[37;42m" + fit(foot, w-1) + "\x1b[0m"
}

// summary is what this member has to say: a headline of a word or two and some lines.
func summary(v node.View) (string, []string) {
	switch v.Phase {
	case "":
		return "", nil
	case "gathering":
		return fmt.Sprintf("%d of %d", v.Heard, v.Seats), []string{"Waiting for members.", "", "Start the same app on another device in this network."}
	case "gallery":
		return "Gallery", []string{"Every seat in this House is taken. This device may watch."}
	}
	me, m, last := v.Members[v.Me], v.State.Motion, v.State.Last
	name := me.Name
	if v.Speaker == v.Me {
		name += ", in the chair"
	}
	about := []string{name, me.Creed, ""}
	switch {
	case v.Speaker == 0 && len(v.Present) < v.Quorum:
		return "No quorum", append(about, fmt.Sprintf("%d of %d members here, %d needed.", len(v.Present), v.Seats, v.Quorum), "Nothing can be decided, so the lamp stays as it is.")
	case v.Speaker == 0:
		return "Order!", append(about, "The House is choosing a Speaker.")
	case m != nil:
		about = append(about, ask(m.On), "")
		if s := m.Speeches[v.Me]; s != "" {
			about = append(about, `"`+s+`"`)
		}
		if b := m.Votes[v.Me]; b != "" {
			return ballot(b), about
		}
		return fmt.Sprint((v.LeftMS + 999) / 1000), about
	case last != nil:
		result := "Thrown out"
		if last.Passed {
			result = "Carried"
		}
		return ballot(last.Votes[v.Me]), append(about, ask(last.On), fmt.Sprintf("%s, %d to %d.", result, last.Ayes, last.Noes))
	}
	return "Ready", append(about, "The House is sitting and has nothing to do.")
}

func ask(on bool) string {
	if on {
		return "Motion: that the lamp be lit."
	}
	return "Motion: that the lamp be put out."
}

func ballot(v house.Vote) string {
	return map[house.Vote]string{house.Aye: "Aye", house.No: "No", house.Abstain: "Abstain"}[v]
}

func (c *canvas) set(x, y int, colour uint8) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h*2 {
		c.px[y*c.w+x] = colour
	}
}

func (c *canvas) member(picture, left, topRow, k int) {
	for y := range 64 * k {
		for x := range 64 * k {
			if colour := web.Members.ColorIndexAt(picture*64+x/k, y/k); colour < 16 {
				c.set(left+x, topRow*2+y, colour)
			}
		}
	}
}

func (c *canvas) headline(s string, left, top int, colour uint8) {
	for _, r := range s {
		from, to := letter(r)
		for x := from; x < to; x++ {
			for y := range web.Letters.Bounds().Dy() - 1 {
				if dark, _, _, _ := web.Letters.At(x, y).RGBA(); dark != 0 {
					c.set(left+x-from, top+y, colour)
				}
			}
		}
		left += to - from
	}
}

func letter(r rune) (from, to int) {
	b := web.Letters.Bounds()
	n := -1
	for x := range b.Dx() {
		if start, _, _, _ := web.Letters.At(x, b.Dy()-1).RGBA(); start != 0 {
			if n++; n == int(r-' ') {
				from = x
			} else if n > int(r-' ') {
				return from, x
			}
		}
	}
	return from, b.Dx()
}

func wrapHeadline(s string, w int) []string {
	return wrapBy(s, w, func(s string) (n int) {
		for _, r := range s {
			from, to := letter(r)
			n += to - from
		}
		return n
	})
}

func wrap(s string, w int) []string {
	return wrapBy(s, w, func(s string) int { return len(s) })
}

func wrapBy(s string, w int, measure func(string) int) []string {
	out := []string{""}
	for _, word := range strings.Fields(s) {
		line := &out[len(out)-1]
		if next := strings.TrimSpace(*line + " " + word); *line == "" || measure(next) <= w {
			*line = next
		} else {
			out = append(out, word)
		}
	}
	return out
}

func (c *canvas) write(s string, x, y int) {
	if y >= 0 && y < c.h {
		copy(c.text[y*c.w+x:(y+1)*c.w], s)
	}
}

// String turns all rows but the last into console codes. A character cell
// shows two pixels: the upper half in one colour, the rest in another.
func (c *canvas) String(pen uint8) string {
	var b strings.Builder
	b.WriteString("\x1b[H")
	front, back := uint8(255), uint8(255)
	use := func(f, k uint8) {
		if f == front && k == back {
			return
		}
		front, back = f, k
		if f >= 8 {
			fmt.Fprintf(&b, "\x1b[0;%d;%dm", 90+f-8, 40+k)
		} else {
			fmt.Fprintf(&b, "\x1b[0;%d;%dm", 30+f, 40+k)
		}
	}
	for y := range c.h - 1 {
		for x := range c.w {
			up, down, t := c.px[2*y*c.w+x], c.px[(2*y+1)*c.w+x], c.text[y*c.w+x]
			switch {
			case t != 0:
				use(pen, room)
				b.WriteByte(t)
			case up == down && up < 8:
				use(pen, up)
				b.WriteByte(' ')
			case up == down:
				use(up, behind[up])
				b.WriteRune('█')
			case down < 8:
				use(up, down)
				b.WriteRune('▀')
			default:
				use(down, behind[up])
				b.WriteRune('▄')
			}
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

// palette tells the Linux console which 16 colours to use.
func palette(light string) string {
	var b strings.Builder
	for i, c := range web.Members.Palette[:16] {
		r, g, bl, _ := c.RGBA()
		hex := fmt.Sprintf("%02x%02x%02x", r>>8, g>>8, bl>>8)
		if i == room {
			hex = light
		}
		fmt.Fprintf(&b, "\x1b]P%x%s", i, hex)
	}
	return b.String()
}

func fit(s string, w int) string {
	if len(s) > w {
		return s[:max(w, 0)]
	}
	return s + strings.Repeat(" ", w-len(s))
}
