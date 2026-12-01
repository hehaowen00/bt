package feed

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAdder records what it is asked to add.
type fakeAdder struct {
	mu    sync.Mutex
	links []string
	data  []string
	dirs  map[string]string // link to the folder it was saved in
}

func (f *fakeAdder) Add(src, dir string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.links = append(f.links, src)

	if f.dirs == nil {
		f.dirs = map[string]string{}
	}

	f.dirs[src] = dir

	return "magnet " + src, nil
}

func (f *fakeAdder) AddData(data []byte, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !strings.HasPrefix(string(data), "d8:announce") {
		return "", errors.New("not a torrent")
	}

	f.data = append(f.data, string(data))

	return "file " + string(data), nil
}

func (f *fakeAdder) got() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.links), slices.Clone(f.data)
}

var fileItems = []struct{ title, guid, path string }{
	{
		"File item",
		"file",
		"a.torrent",
	},
	{
		"Redirect item",
		"redir",
		"b.torrent",
	},
	{
		"Broken item",
		"broken",
		"c.torrent",
	},
}

// feedServer serves an RSS feed whose items can be changed, a .torrent file,
// and a URL that redirects to a magnet link.
type feedServer struct {
	*httptest.Server

	mu    sync.Mutex
	items []string // titles; each item's link is a magnet with its index
}

func newFeedServer(t *testing.T, titles ...string) *feedServer {
	fs := &feedServer{
		items: titles,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, _ *http.Request) {
		fs.mu.Lock()
		defer fs.mu.Unlock()

		var b strings.Builder

		b.WriteString("<rss><channel><title>Test Feed</title>")

		for i, title := range fs.items {
			fmt.Fprintf(&b, "<item><title>%s</title><guid>g%d</guid>", title, i)
			fmt.Fprintf(&b, "<link>magnet:?xt=urn:btih:%040d</link></item>", i)
		}

		for _, f := range fileItems {
			fmt.Fprintf(&b, "<item><title>%s</title><guid>%s</guid>", f.title, f.guid)
			fmt.Fprintf(&b, `<enclosure url="%s/%s" type="application/x-bittorrent"/></item>`, fs.URL, f.path)
		}

		b.WriteString("</channel></rss>")
		_, _ = w.Write([]byte(b.String()))
	})
	mux.HandleFunc("/a.torrent", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("d8:announce...e"))
	})
	mux.HandleFunc("/b.torrent", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "magnet:?xt=urn:btih:dddddddddddddddddddddddddddddddddddddddd", http.StatusFound)
	})
	mux.HandleFunc("/c.torrent", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>login first</html>"))
	})
	mux.HandleFunc("/notfeed", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html></html>"))
	})

	fs.Server = httptest.NewServer(mux)
	t.Cleanup(fs.Close)

	return fs
}

func (fs *feedServer) set(titles ...string) {
	fs.mu.Lock()
	fs.items = titles
	fs.mu.Unlock()
}

type notes struct {
	mu   sync.Mutex
	msgs []string
}

func (n *notes) add(name, msg string, isErr bool) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.msgs = append(n.msgs, fmt.Sprintf("%s: %s (%v)", name, msg, isErr))
}

func (n *notes) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()

	return slices.Clone(n.msgs)
}

func newManager(t *testing.T, path string, ad Adder, n *notes) *Manager {
	t.Helper()

	m, err := New(Config{
		Path:     path,
		Adder:    ad,
		Interval: time.Hour,
		Notify:   n.add,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(m.Close)

	return m
}

// waitFor polls until ok holds.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func fetched(m *Manager, u string, n int) func() bool {
	return func() bool {
		for _, f := range m.Feeds() {
			if f.URL == u && !f.Fetching && !f.Updated.IsZero() && len(f.Items) == n {
				return true
			}
		}

		return false
	}
}

func magnetFor(i int) string {
	return fmt.Sprintf("magnet:?xt=urn:btih:%040d", i)
}

func (f *fakeAdder) dir(link string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.dirs[link]
}

// waitAdded waits until ad has added exactly the magnets for the indices.
func waitAdded(t *testing.T, ad *fakeAdder, want ...int) {
	t.Helper()

	wantLinks := make([]string, len(want))

	for i, n := range want {
		wantLinks[i] = magnetFor(n)
	}

	slices.Sort(wantLinks)

	var links []string

	deadline := time.Now().Add(3 * time.Second)

	for {
		links, _ = ad.got()
		slices.Sort(links)

		if slices.Equal(links, wantLinks) {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("added %q, want %q", links, wantLinks)
		}

		time.Sleep(10 * time.Millisecond)
	}

	// and nothing more turns up
	time.Sleep(50 * time.Millisecond)

	links, _ = ad.got()
	if len(links) != len(wantLinks) {
		t.Fatalf("then added %q", links)
	}
}

func TestRules(t *testing.T) {
	srv := newFeedServer(t, "Show S01E01 1080p", "Show S01E01 720p", "Other thing")
	ad := &fakeAdder{}
	n := &notes{}
	path := filepath.Join(t.TempDir(), "feeds.json")
	m := newManager(t, path, ad, n)
	u := srv.URL + "/feed"

	err := m.AddFeed(Feed{
		URL: u,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "first fetch", fetched(m, u, 6))

	f := m.Feeds()[0]
	if f.Title != "Test Feed" || f.Label() != "Test Feed" {
		t.Errorf("title %q, label %q", f.Title, f.Label())
	}

	// a new rule adds what it matches in the feed now, into its folder
	err = m.AddRule(u, Rule{
		Include: `show .*`,
		Exclude: `720p`,
		Dir:     "/tv/show",
	})
	if err != nil {
		t.Fatal(err)
	}

	waitAdded(t, ad, 0)

	saved := ad.dir(magnetFor(0))
	if saved != "/tv/show" {
		t.Errorf("saved in %q", saved)
	}

	items := m.Feeds()[0].Items
	if !items[0].Matches || items[0].Rule != 0 || items[1].Matches || items[1].Rule != -1 {
		t.Errorf("matches: %+v", items[:2])
	}

	// later items the rule matches are added as they appear
	srv.set("Show S01E01 1080p", "Show S01E01 720p", "Other thing", "Show S01E02 720p", "SHOW S01E02 1080P")
	m.Refresh(u)
	waitFor(t, "second fetch", fetched(m, u, 8))
	waitAdded(t, ad, 0, 4)

	// a changed rule adds its matches now: the 720p ones; E01 1080p is not
	// added twice
	err = m.SetRule(u, 0, Rule{
		Include: `show .*`,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitAdded(t, ad, 0, 1, 3, 4)

	saved = ad.dir(magnetFor(1))
	if saved != "" {
		t.Errorf("rule without a folder saved in %q", saved)
	}

	// a second rule; the first that matches an item wins
	err = m.AddRule(u, Rule{
		Include: "other",
		Dir:     "/other",
	})
	if err != nil {
		t.Fatal(err)
	}

	waitAdded(t, ad, 0, 1, 2, 3, 4)

	saved = ad.dir(magnetFor(2))
	if saved != "/other" {
		t.Errorf("second rule saved in %q", saved)
	}

	// a restart keeps the rules and what was added, and adds nothing more
	m.Close()

	ad2 := &fakeAdder{}
	m2 := newManager(t, path, ad2, n)
	waitFor(t, "fetch after restart", fetched(m2, u, 8))
	waitAdded(t, ad2)

	f = m2.Feeds()[0]
	if len(f.Rules) != 2 || f.Rules[1].Dir != "/other" {
		t.Errorf("rules after restart: %+v", f.Rules)
	}

	if !f.Items[0].Added || !f.Items[4].Added {
		t.Error("added marks lost on restart")
	}

	err = m2.RemoveRule(u, 0)
	if err != nil || len(m2.Feeds()[0].Rules) != 1 {
		t.Errorf("remove rule: %v, %+v", err, m2.Feeds()[0].Rules)
	}
}

// A feed followed with rules adds their matches once it is fetched.
func TestRulesBeforeFetch(t *testing.T) {
	srv := newFeedServer(t, "Wanted one", "Not this")
	ad := &fakeAdder{}
	m := newManager(t, "", ad, &notes{})

	err := m.AddFeed(Feed{
		URL: srv.URL + "/feed",
		Rules: []Rule{
			{
				Include: "wanted",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	waitAdded(t, ad, 0)
}

// A feeds.json from before rules keeps its filter as the first rule.
func TestOldFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feeds.json")

	err := os.WriteFile(
		path,
		[]byte(`[{"url": "http://127.0.0.1:1/feed", "filter": "show.*1080p", "primed": true}]`),
		0o600,
	)
	if err != nil {
		t.Fatal(err)
	}

	m := newManager(t, path, &fakeAdder{}, &notes{})

	rules := m.Feeds()[0].Rules
	if len(rules) != 1 || rules[0].Include != "show.*1080p" {
		t.Errorf("rules %+v", rules)
	}
}

func TestAddItem(t *testing.T) {
	srv := newFeedServer(t, "One")
	ad := &fakeAdder{}
	n := &notes{}
	m := newManager(t, "", ad, n)
	u := srv.URL + "/feed"

	err := m.AddFeed(Feed{
		URL: u,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "fetch", fetched(m, u, 4))

	ids := []string{"g0", "file", "redir", "broken"}

	for _, id := range ids {
		m.AddItem(u, id)
	}

	waitFor(t, "adds", func() bool {
		return len(n.all()) == 4
	})

	links, data := ad.got()
	slices.Sort(links)

	wantLinks := []string{
		fmt.Sprintf("magnet:?xt=urn:btih:%040d", 0),
		"magnet:?xt=urn:btih:" + strings.Repeat("d", 40),
	}
	slices.Sort(wantLinks)

	if !slices.Equal(links, wantLinks) {
		t.Errorf("magnets added: %q", links)
	}

	if !slices.Equal(data, []string{"d8:announce...e"}) {
		t.Errorf("files added: %q", data)
	}

	items := m.Feeds()[0].Items
	for _, it := range items {
		if it.Added != (it.ID != "broken") {
			t.Errorf("%s added = %v", it.ID, it.Added)
		}
	}

	broken := slices.ContainsFunc(n.all(), func(s string) bool {
		return strings.Contains(s, "did not give a .torrent file") && strings.HasSuffix(s, "(true)")
	})
	if !broken {
		t.Errorf("no error for the broken item: %q", n.all())
	}
}

func TestFeedErrorsAndEdits(t *testing.T) {
	srv := newFeedServer(t)
	m := newManager(t, "", &fakeAdder{}, &notes{})

	bads := []Feed{
		{
			URL: "ftp://example.org/feed",
		},
		{
			URL: "not a url",
		},
		{
			URL: srv.URL + "/feed",
			Rules: []Rule{
				{
					Include: "(",
				},
			},
		},
	}

	for _, bad := range bads {
		err := m.AddFeed(bad)
		if err == nil {
			t.Errorf("AddFeed(%+v) succeeded", bad)
		}
	}

	u := srv.URL + "/notfeed"

	err := m.AddFeed(Feed{
		URL: u,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = m.AddFeed(Feed{
		URL: u,
	})
	if err == nil {
		t.Error("the same feed added twice")
	}

	waitFor(t, "the error", func() bool {
		return m.Feeds()[0].Err != ""
	})

	bad := []Rule{
		{
			Include: "[",
		},
		{
			Include: "ok",
			Exclude: "(",
		},
		{
			Include: "  ",
		},
	}

	for _, r := range bad {
		err = m.AddRule(u, r)
		if err == nil {
			t.Errorf("bad rule %+v taken", r)
		}
	}

	err = m.SetRule(u, 5, Rule{
		Include: "x",
	})
	if err == nil {
		t.Error("SetRule on a rule that is not there")
	}

	err = m.SetName(u, "  Mine ")
	if err != nil || m.Feeds()[0].Label() != "Mine" {
		t.Errorf("rename: %v, %q", err, m.Feeds()[0].Label())
	}

	err = m.Remove(u)
	if err != nil || len(m.Feeds()) != 0 {
		t.Errorf("remove: %v, %d left", err, len(m.Feeds()))
	}
}

func TestRemember(t *testing.T) {
	var seen []string

	for i := range maxSeen + 10 {
		seen = remember(seen, []Item{
			{
				ID: fmt.Sprint(i),
			},
		})
	}

	if len(seen) != maxSeen+1 || seen[0] != fmt.Sprint(maxSeen+9) {
		t.Fatalf("len %d, first %s", len(seen), seen[0])
	}
}
