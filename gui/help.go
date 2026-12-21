package main

import (
	"github.com/DemiCloud/DemiGlass/ui"
)

var helpKeys = [][2]string{
	{"space / enter", "play, pause, resume"},
	{"s", "stop the stream"},
	{"j k / arrows", "move in the focused pane"},
	{"g / G", "first / last row"},
	{"ctrl+tab", "switch between stations and recent tracks"},
	{"b", "show or hide the music browser"},
	{"o", "organized list or random station order"},
	{"f", "favorite a station, or pick a song in tracks"},
	{"- / +", "volume down or up by 5"},
	{"m", "mute or unmute"},
	{"r", "surprise me with a random station"},
	{"[ / ]", "previous / next station"},
	{"n / p", "next / previous station"},
	{"1-9", "tune the nth visible station"},
	{"t / T", "next / previous colour theme"},
	{"/", "find a station"},
	{"?", "this key sheet"},
}

// helpBody is the content of the Keys dialog.
type helpBody struct{}

func (h *helpBody) Draw(c *ui.Canvas, r ui.Rect) {
	th := c.Theme()
	y := r.Y
	keyW := c.Px(132)
	for _, kv := range helpKeys {
		c.Text(c.Ellipsize(kv[0], keyW-c.Px(8), 13, true), r.X, y, 13, true, th.Text)
		c.Text(c.Ellipsize(kv[1], max(r.W-keyW, 0), 13, false), r.X+keyW, y, 13, false, th.Muted)
		y += c.LineHeight(13, false) + c.Px(5)
	}
}

func (h *helpBody) Event(e ui.Event) bool { return false }

func (g *gui) showHelp() {
	d := &ui.Dialog{
		Title:    "Keys",
		Body:     &helpBody{},
		BodySize: ui.Size{W: 440, H: 430},
		Right:    []ui.DialogButton{{Label: "OK", Default: true, Cancel: true}},
	}
	d.Open(g.app)
}
