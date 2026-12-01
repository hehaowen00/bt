package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"bt/feed"
)

const testFeed = `<rss><channel><title>Test Releases</title>
<item><title>Big Show S01E01 1080p</title><guid>1</guid>
<link>magnet:?xt=urn:btih:1111111111111111111111111111111111111111&amp;dn=Big+Show+S01E01</link>
<pubDate>Tue, 01 Dec 2026 10:00:00 +0000</pubDate></item>
<item><title>Other Thing 720p</title><guid>2</guid>
<link>magnet:?xt=urn:btih:2222222222222222222222222222222222222222&amp;dn=Other+Thing</link></item>
</channel></rss>`

func newFeedApp(t *testing.T, w, h int) (*App, tcell.SimulationScreen, string) {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte(testFeed))
	}))
	t.Cleanup(srv.Close)

	a, s := newTestApp(t, w, h)

	m, err := feed.New(feed.Config{
		Adder:    a.sess,
		Interval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(m.Close)
	a.feeds = m

	return a, s, srv.URL + "/rss"
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func TestFeedsView(t *testing.T) {
	a, s, u := newFeedApp(t, 110, 34)

	press(a, "f")
	a.draw()

	got := screenText(s)
	if !strings.Contains(got, strNoFeeds) {
		t.Fatalf("empty feeds view:\n%s", got)
	}

	// follow the feed: the focus moves to its rules
	press(a, "a")
	a.cmd.paste(u)
	pressKey(a, tcell.KeyEnter, 0)

	if a.fv.focus != paneRules {
		t.Errorf("focus %d after following", a.fv.focus)
	}

	waitUntil(t, "the fetch", func() bool {
		f := a.feeds.Feeds()
		return len(f) == 1 && len(f[0].Items) == 2
	})

	// nothing is added without a rule
	if len(a.sess.List()) != 0 {
		t.Fatal("a feed with no rules added a torrent")
	}

	// a rule: include, exclude, folder; what it matches now is added
	dir := t.TempDir()

	press(a, "a")
	press(a, `s01e\d+`)
	pressKey(a, tcell.KeyEnter, 0)
	press(a, "720p")
	pressKey(a, tcell.KeyEnter, 0)
	a.cmd.paste(dir)
	pressKey(a, tcell.KeyEnter, 0)

	if a.cmd.prompt != nil {
		t.Fatalf("still asking %q", a.cmd.prompt.label)
	}

	waitUntil(t, "the rule's add", func() bool {
		return len(a.sess.List()) == 1
	})

	name := a.sess.List()[0].Name
	if name != "Big Show S01E01" {
		t.Errorf("rule added %q", name)
	}

	d, _ := a.sess.Detail(a.sess.List()[0].Hash)
	if d == nil || d.Dir != dir {
		t.Errorf("saved in %v, want %s", d, dir)
	}

	waitUntil(t, "the added mark", func() bool {
		return a.feeds.Feeds()[0].Items[0].Added
	})

	a.draw()
	got = screenText(s)
	t.Logf("\n%s", got)

	wants := []string{
		"Test Releases",
		strRules,
		`s01e\d+`,
		"720p",
		filepath.Base(dir),
		"Big Show S01E01 1080p",
		"Other Thing 720p",
		strAdded,
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("screen lacks %q", want)
		}
	}

	// to the items, down one, and add it by hand
	pressKey(a, tcell.KeyTab, 0)
	press(a, "j")
	pressKey(a, tcell.KeyEnter, 0)

	waitUntil(t, "the add", func() bool {
		return len(a.sess.List()) == 2
	})

	// change the rule: each prompt starts with what is there
	pressKey(a, tcell.KeyBacktab, 0)
	pressKey(a, tcell.KeyEnter, 0)

	text := a.cmd.prompt.edit.String()
	if text != `s01e\d+` {
		t.Errorf("include prompt starts with %q", text)
	}

	pressKey(a, tcell.KeyEnter, 0)

	text = a.cmd.prompt.edit.String()
	if text != "720p" {
		t.Errorf("exclude prompt starts with %q", text)
	}

	pressKey(a, tcell.KeyCtrlU, 0)
	pressKey(a, tcell.KeyEnter, 0)
	pressKey(a, tcell.KeyEnter, 0)

	rules := a.feeds.Feeds()[0].Rules
	if len(rules) != 1 || rules[0].Exclude != "" || rules[0].Dir != dir {
		t.Errorf("rules after the edit: %+v", rules)
	}

	// a rule that does not compile is refused at its prompt
	press(a, "a")
	press(a, "(")
	pressKey(a, tcell.KeyEnter, 0)

	if a.cmd.prompt != nil || len(a.feeds.Feeds()[0].Rules) != 1 {
		t.Error("a broken include was taken")
	}

	// delete the rule, then rename and unfollow the feed
	press(a, "dd")
	press(a, "y")

	nRules := len(a.feeds.Feeds()[0].Rules)
	if nRules != 0 {
		t.Errorf("%d rules after deleting", nRules)
	}

	pressKey(a, tcell.KeyEscape, 0)
	press(a, "n")
	press(a, "Mine")
	pressKey(a, tcell.KeyEnter, 0)

	l := a.feeds.Feeds()[0].Label()
	if l != "Mine" {
		t.Errorf("label %q", l)
	}

	press(a, "dd")
	press(a, "y")

	n := len(a.feeds.Feeds())
	if n != 0 {
		t.Errorf("%d feeds after removing", n)
	}

	press(a, "[")

	if a.page != pageTorrents {
		t.Error("[ did not go back to the Torrents tab")
	}

	a.draw()

	got = screenText(s)
	if !strings.Contains(got, "Other Thing") || !strings.Contains(got, "Big Show S01E01") {
		t.Errorf("torrent list:\n%s", got)
	}
}

func TestFeedsViewSmall(t *testing.T) {
	sizes := [][2]int{{20, 6}, {40, 10}, {80, 12}}
	for _, size := range sizes {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _, u := newFeedApp(t, size[0], size[1])

			err := a.feeds.AddFeed(feed.Feed{
				URL: u,
			})
			if err != nil {
				t.Fatal(err)
			}

			waitUntil(t, "the fetch", func() bool {
				return len(a.feeds.Feeds()[0].Items) == 2
			})

			press(a, "f")
			a.draw()
			pressKey(a, tcell.KeyTab, 0)
			press(a, "jjGgg")
			a.draw()
		})
	}
}

func TestTabs(t *testing.T) {
	a, s, _ := newFeedApp(t, 100, 30)

	a.draw()

	got := screenText(s)
	first := strings.SplitN(got, "\n", 2)[0]

	if !strings.Contains(first, strTorrents+" 0") || !strings.Contains(first, strFeeds+" 0") {
		t.Fatalf("tab bar: %q", first)
	}

	steps := []struct {
		keys string
		key  tcell.Key
		alt  rune
		want int
	}{
		{
			keys: "]",
			want: pageFeeds,
		},
		{
			keys: "]",
			want: pageTorrents,
		},
		{
			keys: "gt",
			want: pageFeeds,
		},
		{
			keys: "gT",
			want: pageTorrents,
		},
		{
			keys: "f",
			want: pageFeeds,
		},
		{
			keys: "[",
			want: pageTorrents,
		},
		{
			alt:  '2',
			want: pageFeeds,
		},
		{
			alt:  '1',
			want: pageTorrents,
		},
	}

	for i, st := range steps {
		if st.alt != 0 {
			a.key(tcell.NewEventKey(tcell.KeyRune, st.alt, tcell.ModAlt))
		} else {
			press(a, st.keys)
		}

		if a.page != st.want {
			t.Fatalf("step %d (%q %q): page %d, want %d", i, st.keys, st.alt, a.page, st.want)
		}

		a.draw()
	}

	// a click on the Feeds tab, then on the Torrents tab
	a.mouse(tcell.NewEventMouse(a.pageX[pageFeeds]+1, 0, tcell.Button1, tcell.ModNone))
	a.mouse(tcell.NewEventMouse(a.pageX[pageFeeds]+1, 0, tcell.ButtonNone, tcell.ModNone))

	if a.page != pageFeeds {
		t.Fatal("click did not open the Feeds tab")
	}

	a.draw()

	got = screenText(s)
	if !strings.Contains(got, strNoFeeds) {
		t.Errorf("feeds page:\n%s", got)
	}

	a.mouse(tcell.NewEventMouse(a.pageX[pageTorrents]+1, 0, tcell.Button1, tcell.ModNone))

	if a.page != pageTorrents {
		t.Fatal("click did not open the Torrents tab")
	}

	// the feeds page keeps its place between visits
	a.fv.focus = paneItems
	press(a, "]")

	if a.fv.focus != paneItems {
		t.Error("feeds focus lost")
	}

	// q quits from the Feeds tab, as from any other
	press(a, "q")

	if !a.quit {
		t.Error("q did not quit from the Feeds tab")
	}
}

func TestNoFeedsTab(t *testing.T) {
	a, s := newTestApp(t, 100, 30)

	a.draw()

	first := strings.SplitN(screenText(s), "\n", 2)[0]
	if strings.Contains(first, strFeeds) {
		t.Errorf("a Feeds tab without feeds: %q", first)
	}

	press(a, "]")

	if a.page != pageTorrents {
		t.Error("] left the only tab")
	}
}

// The palette opens on the Feeds tab, with the commands for feeds and
// without those for the torrent selected out of sight.
func TestFeedsPalette(t *testing.T) {
	a, _, u := newFeedApp(t, 100, 30)

	err := a.feeds.AddFeed(feed.Feed{
		URL: u,
	})
	if err != nil {
		t.Fatal(err)
	}

	press(a, "f")

	openKeys := []func(){
		func() {
			press(a, ":")
		},
		func() {
			pressKey(a, tcell.KeyCtrlP, 0)
		},
	}

	for i, open := range openKeys {
		open()

		if a.cmd.prompt == nil || a.cmd.prompt.label != promptCommand {
			t.Fatalf("key %d did not open the palette", i)
		}

		names := strings.Join(a.cmd.prompt.matches, "|")

		wants := []string{cmdAddRule, cmdEditRule, cmdDropFeed, cmdHelp, cmdTorrents}
		for _, want := range wants {
			if !strings.Contains(names, want) {
				t.Errorf("palette lacks %q: %s", want, names)
			}
		}

		nots := []string{cmdPause, cmdRemove, cmdCopyMagnet}
		for _, not := range nots {
			if strings.Contains(names, not) {
				t.Errorf("palette has %q on the Feeds tab", not)
			}
		}

		pressKey(a, tcell.KeyEscape, 0)
	}

	// a command from it works
	press(a, ":")
	press(a, "add rule")
	pressKey(a, tcell.KeyEnter, 0)

	if a.cmd.prompt == nil || a.cmd.prompt.label != promptRuleInclude {
		t.Fatalf("Add Rule did not ask for the rule")
	}

	pressKey(a, tcell.KeyEscape, 0)

	// and the Torrents tab has its own commands, not those for feeds
	press(a, "[")
	press(a, ":")

	names := strings.Join(a.cmd.prompt.matches, "|")
	if !strings.Contains(names, cmdPause) || strings.Contains(names, cmdAddRule) {
		t.Errorf("torrents palette: %s", names)
	}
}
