package app

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"bt/metainfo"
)

// eventClipboard carries clipboard text read by a helper program.
type eventClipboard struct {
	tcell.EventTime
	text string
}

// clipboardCommands lists the programs that print the system clipboard, in
// the order they are tried.
func clipboardCommands() [][]string {
	if runtime.GOOS == "darwin" {
		return [][]string{{"pbpaste"}}
	}

	var cmds [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cmds = append(cmds, []string{"wl-paste", "--no-newline"})
	}

	return append(cmds,
		[]string{"xclip", "-o", "-selection", "clipboard"},
		[]string{"xsel", "--clipboard", "--output"},
	)
}

// readClipboard prints the clipboard through the first helper program that
// works; ok is false when none does.
func readClipboard() (text string, ok bool) {
	for _, argv := range clipboardCommands() {
		if _, err := exec.LookPath(argv[0]); err != nil {
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
		cancel()

		if err == nil {
			return string(out), true
		}
	}

	return "", false
}

// fillFromClipboard puts a magnet link on the clipboard into p once it is
// read. A helper program is tried first; without one, the terminal is asked
// (OSC 52), which works over SSH where the terminal allows it.
func (a *App) fillFromClipboard(p *prompt) {
	a.clipFor = p

	go func() {
		text, ok := readClipboard()
		if !ok {
			a.s.GetClipboard()
			return
		}

		ev := &eventClipboard{text: text}
		ev.SetEventNow()
		_ = a.s.PostEvent(ev)
	}()
}

// clipboard fills the prompt that asked for the clipboard, if it is still
// open and untouched and the clipboard holds a magnet link for a torrent not
// already added.
func (a *App) clipboard(text string) {
	p := a.clipFor
	a.clipFor = nil

	text = strings.TrimSpace(text)
	if p == nil || a.cmd.prompt != p || p.edit.String() != "" ||
		!strings.HasPrefix(text, "magnet:") || strings.ContainsAny(text, " \t\r\n") {
		return
	}

	m, err := metainfo.ParseMagnet(text)
	if err != nil || a.hasTorrent(m.InfoHash.Hex()) {
		return
	}

	p.edit.set(text)
	a.cmd.edited()
	a.draw()
}

// hasTorrent reports whether the torrent with this info hash is in the list.
func (a *App) hasTorrent(hash string) bool {
	for _, t := range a.sess.List() {
		if t.Hash == hash {
			return true
		}
	}

	return false
}
