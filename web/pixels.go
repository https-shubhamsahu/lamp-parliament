package web

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
)

// Members is one row of ten 64 by 64 pictures: every member without and with
// the Speaker's wig. Colour numbers from 16 up are see-through.
var Members = load(membersPNG).(*image.Paletted)

// Letters holds the headline letters, space to tilde. Its last row marks the
// column where each letter starts.
var Letters = load(lettersPNG)

//go:embed pixels/members.png
var membersPNG []byte

//go:embed pixels/letters.png
var lettersPNG []byte

func load(b []byte) image.Image {
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err) // it is inside the program, so this is a mistake at build time
	}
	return m
}
