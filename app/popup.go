package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// The palette and the toasts: what the user types floats in a box over the
// upper middle of the screen, and what they are told stacks up in the
// bottom right corner until it fades.

const (
	maxToasts    = 4
	infoFor      = 4 * time.Second
	errorFor     = 10 * time.Second
	paletteRows  = 10 // items listed at once
	paletteWidth = 72
	toastWidth   = 60
)

type toast struct {
	text   string
	format string // what made it, so a repeat replaces it rather than stacking
	kind   msgKind
	until  time.Time
}

func (c *cmdline) clock() time.Time {
	if c.now != nil {
		return c.now()
	}

	return time.Now()
}

// toast shows a message. One from the same format as the newest replaces
// it, so progress counting up stays one toast.
func (c *cmdline) toast(kind msgKind, format string, args ...any) {
	ttl := infoFor

	if kind == msgError {
		ttl = errorFor
	}

	t := toast{
		text:   fmt.Sprintf(format, args...),
		format: format,
		kind:   kind,
		until:  c.clock().Add(ttl),
	}

	n := len(c.toasts)
	if n > 0 && c.toasts[n-1].format == format {
		c.toasts[n-1] = t
		return
	}

	c.toasts = append(c.toasts, t)

	if len(c.toasts) > maxToasts {
		c.toasts = c.toasts[len(c.toasts)-maxToasts:]
	}
}

// live drops the toasts whose time is up and returns the rest.
func (c *cmdline) live() []toast {
	now := c.clock()
	kept := c.toasts[:0]

	for _, t := range c.toasts {
		if now.Before(t.until) {
			kept = append(kept, t)
		}
	}

	c.toasts = kept

	return kept
}

// last is the newest message still showing, "" for none.
func (c *cmdline) last() string {
	l := c.live()
	if len(l) == 0 {
		return ""
	}

	return l[len(l)-1].text
}

// drawToasts stacks the messages, newest at the bottom, in one box whose
// bottom edge is on row bottom.
func (c *cmdline) drawToasts(cv canvas, bottom int) {
	toasts := c.live()
	if len(toasts) == 0 {
		return
	}

	inner := min(toastWidth, cv.w-4)
	if inner < 8 {
		return
	}

	type line struct {
		text string
		st   tcell.Style
	}

	var lines []line

	textW := 0

	for _, t := range toasts {
		st := stNormal

		if t.kind == msgError {
			st = stError
		}

		for _, l := range wrap(t.text, inner) {
			lines = append(lines, line{
				text: l,
				st:   st,
			})
			textW = max(textW, width(l))
		}
	}

	// keep the newest when there is not room for all
	room := bottom - 2
	if room < 1 {
		return
	}

	if len(lines) > room {
		lines = lines[len(lines)-room:]
	}

	w := textW + 4
	h := len(lines) + 2
	box := cv.sub(cv.w-w, bottom-h+1, w, h)
	box.fill(stNormal)
	in := box.box("", "", false)

	for i, l := range lines {
		in.text(1, i, l.text, l.st)
	}
}

// wrap breaks s into lines of at most w cells, at spaces where it can.
func wrap(s string, w int) []string {
	var out []string

	for _, para := range strings.Split(s, "\n") {
		line := ""

		for _, word := range strings.Fields(para) {
			for width(word) > w {
				if line != "" {
					out = append(out, line)
					line = ""
				}

				cut := truncateCells(word, w)
				out = append(out, cut)
				word = word[len(cut):]
			}

			switch {
			case line == "":
				line = word
			case width(line)+1+width(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}

		out = append(out, line)
	}

	return out
}

// truncateCells is the longest start of s that fits in w cells, with no
// ellipsis.
func truncateCells(s string, w int) string {
	used := 0

	for i, r := range s {
		rw := width(string(r))
		if used+rw > w {
			return s[:i]
		}

		used += rw
	}

	return s
}

// title is the prompt's label as a box title: "Add (file or magnet): "
// becomes "Add (file or magnet)".
func (p *prompt) title() string {
	return strings.TrimRight(strings.TrimSpace(p.label), ":")
}

// drawPalette floats the prompt in a box over the screen: its title, the
// text being typed, and the list to pick from or the completions.
func (c *cmdline) drawPalette(cv canvas) {
	p := c.prompt
	if p == nil {
		c.menuRows = 0
		return
	}

	w := min(paletteWidth, cv.w-2)
	if w < 12 || cv.h < 5 {
		c.menuRows = 0
		return
	}

	inner := w - 4

	var body []string

	if p.confirm {
		body = wrap(p.title(), inner)
	}

	showList := len(p.matches) > 1 || p.pick != nil && len(p.matches) > 0
	rows := 0

	if showList {
		rows = min(len(p.matches), paletteRows)
	}

	h := 3 + len(body)

	if rows > 0 {
		h += 1 + rows
	}

	top := max(1, min(cv.h/5, cv.h-h-1))
	h = min(h, cv.h-top-1)
	x := (cv.w - w) / 2

	box := cv.sub(x, top, w, h)
	box.fill(stNormal)

	title := p.title()

	if p.confirm {
		title = strConfirm
	}

	in := box.box(title, "", true)
	in = in.sub(1, 0, in.w-2, in.h)

	if p.confirm {
		for i, l := range body {
			in.text(0, i, l, stBold)
		}

		in.text(0, len(body), strConfirmKeys, stDim)
		c.menuRows = 0

		return
	}

	c.drawInput(in, 0)

	if rows == 0 || in.h < 3 {
		c.menuRows = 0
		return
	}

	// a rule across the box between the text and the list
	for i := range box.w {
		r := '─'

		switch i {
		case 0:
			r = '├'
		case box.w - 1:
			r = '┤'
		}

		box.s.SetContent(box.x+i, box.y+2, r, nil, stInfo)
	}

	list := in.sub(0, 2, in.w, in.h-2)
	rows = min(rows, list.h)
	first := 0

	if p.sel >= rows {
		first = p.sel - rows + 1
	}

	c.menuY = list.y
	c.menuRows = rows
	c.menuTop = first

	for i := range rows {
		m := p.matches[first+i]
		st := stNormal

		if first+i == p.sel {
			st = stSelected
			list.fillRow(0, i, st)
		}

		aside := ""

		if p.aside != nil {
			aside = p.aside(m)
		}

		list.textMax(1, i, list.w-width(aside)-3, m, st)

		if aside != "" {
			asideSt := stDim

			if first+i == p.sel {
				asideSt = st
			}

			list.right(0, i, list.w-1, aside, asideSt)
		}
	}
}

// drawInput draws the text being typed after a prompt sign, keeping the
// cursor in view, and puts the terminal's cursor there.
func (c *cmdline) drawInput(cv canvas, y int) {
	p := c.prompt
	used := cv.text(0, y, "> ", stAccent)
	avail := cv.w - used - 1

	// show the tail when the text is too long for the box
	before := string(p.edit.r[:p.edit.cur])
	shift := max(0, width(before)-avail)
	shown := p.edit.r

	for shift > 0 && len(shown) > 0 {
		shift -= width(string(shown[0]))
		shown = shown[1:]
	}

	cv.textMax(used, y, avail, string(shown), stNormal)
	cv.s.ShowCursor(cv.x+used+min(width(before), avail), cv.y+y)
}

// mouse handles a mouse event while the palette is open: the wheel moves
// through the list, and a click on an item picks it. It reports whether the
// event was the palette's; clicks elsewhere are, and do nothing.
func (c *cmdline) mouse(btn tcell.ButtonMask, pressed bool, y int) bool {
	p := c.prompt
	if p == nil || p.confirm {
		return p != nil
	}

	switch {
	case btn&tcell.WheelUp != 0:
		c.cycle(-1)
	case btn&tcell.WheelDown != 0:
		c.cycle(1)
	case pressed && y >= c.menuY && y < c.menuY+c.menuRows:
		i := c.menuTop + y - c.menuY
		if i >= len(p.matches) {
			break
		}

		if p.pick != nil {
			p.sel = i
			c.key(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))

			break
		}

		// a completion: take it into the text, as Tab would
		p.sel = i
		p.edit.set(p.matches[i])
	}

	return true
}
