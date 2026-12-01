package app

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestToasts(t *testing.T) {
	a, s := newTestApp(t, 80, 24)
	now := time.Unix(1_000_000, 0)
	a.cmd.now = func() time.Time {
		return now
	}

	a.cmd.info(msgPaused, "one")
	a.cmd.info(msgHashing, "x", 10)
	a.cmd.info(msgHashing, "x", 20)
	a.cmd.error("broken %s", "thing")
	a.draw()

	got := screenText(s)

	wants := []string{"Paused one", "Hashing x: 20%", "broken thing"}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("screen lacks %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "Hashing x: 10%") {
		t.Error("a repeated message stacked instead of replacing")
	}

	// infos fade first, errors later
	now = now.Add(infoFor + time.Second)
	a.draw()
	got = screenText(s)

	if strings.Contains(got, "Paused one") || !strings.Contains(got, "broken thing") {
		t.Errorf("after the info time:\n%s", got)
	}

	now = now.Add(errorFor)

	if a.cmd.last() != "" {
		t.Errorf("still showing %q", a.cmd.last())
	}

	for i := range maxToasts + 3 {
		a.cmd.error("e%d", i)
		a.cmd.info("i%d", i)
	}

	n := len(a.cmd.live())
	if n != maxToasts {
		t.Errorf("%d toasts kept, want %d", n, maxToasts)
	}
}

func TestPalettePopup(t *testing.T) {
	a, s := newTestApp(t, 90, 24)
	addTestTorrent(t, a)
	a.refresh()

	press(a, ":")
	press(a, "next theme")
	a.draw()

	got := screenText(s)
	if !strings.Contains(got, cmdNextTheme) || !strings.Contains(got, "> next theme") {
		t.Fatalf("palette:\n%s", got)
	}

	// the bottom row is the status bar, with no command line under it
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, appName) {
		t.Errorf("bottom row is %q", last)
	}

	// a click on the item runs it
	before := a.cfg.Theme
	a.mouse(tcell.NewEventMouse(30, a.cmd.menuY, tcell.Button1, tcell.ModNone))

	if a.cmd.prompt != nil || a.cfg.Theme == before {
		t.Errorf("click: prompt %v, theme %q", a.cmd.prompt != nil, a.cfg.Theme)
	}

	// a confirmation shows its question in the box
	a.mouse(tcell.NewEventMouse(30, a.cmd.menuY, tcell.ButtonNone, tcell.ModNone))
	press(a, "D")
	a.draw()

	got = screenText(s)
	if !strings.Contains(got, strConfirm) || !strings.Contains(got, sprintf(promptDelete, "Example Set")) {
		t.Errorf("confirm:\n%s", got)
	}

	// clicks behind an open question do nothing
	sel := a.sel
	a.mouse(tcell.NewEventMouse(5, a.listY, tcell.Button1, tcell.ModNone))

	if a.cmd.prompt == nil || a.sel != sel {
		t.Error("a click went through the question")
	}

	press(a, "n")

	if a.cmd.prompt != nil || len(a.sess.List()) != 1 {
		t.Error("n did not cancel the removal")
	}
}

func TestWrap(t *testing.T) {
	got := wrap("aaa bbb ccccccccccc d", 5)
	want := []string{"aaa", "bbb", "ccccc", "ccccc", "c d"}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}
