package feed

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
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
}

func (f *fakeAdder) Add(src, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.links = append(f.links, src)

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

func TestFilterAddsOnlyNewMatches(t *testing.T) {
	srv := newFeedServer(t, "Show S01E01 1080p", "Show S01E01 720p", "Other thing")
	ad := &fakeAdder{}
	n := &notes{}
	path := filepath.Join(t.TempDir(), "feeds.json")
	m := newManager(t, path, ad, n)
	u := srv.URL + "/feed"

	err := m.AddFeed(Feed{
		URL:    u,
		Filter: `show .* 1080p`,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "first fetch", fetched(m, u, 6))

	// the first fetch only lists: what is there already is not new
	links, _ := ad.got()
	if len(links) != 0 {
		t.Fatalf("first fetch added %q", links)
	}

	f := m.Feeds()[0]
	if f.Title != "Test Feed" || f.Label() != "Test Feed" {
		t.Errorf("title %q, label %q", f.Title, f.Label())
	}

	if !f.Items[0].Matches || f.Items[1].Matches || f.Items[2].Matches {
		t.Errorf("matches: %+v", f.Items[:3])
	}

	// two new episodes, one matching; the old matching one is not added again
	srv.set("Show S01E01 1080p", "Show S01E01 720p", "Other thing", "Show S01E02 720p", "SHOW S01E02 1080P")
	m.Refresh(u)
	waitFor(t, "second fetch", fetched(m, u, 8))
	waitFor(t, "the auto add", func() bool {
		links, _ := ad.got()
		return len(links) > 0
	})

	links, _ = ad.got()
	if !slices.Equal(links, []string{fmt.Sprintf("magnet:?xt=urn:btih:%040d", 4)}) {
		t.Fatalf("added %q", links)
	}

	waitFor(t, "added mark", func() bool {
		return m.Feeds()[0].Items[4].Added
	})

	// a restart remembers what was seen: nothing more is added
	m.Close()

	ad2 := &fakeAdder{}
	m2 := newManager(t, path, ad2, n)
	waitFor(t, "fetch after restart", fetched(m2, u, 8))

	if !m2.Feeds()[0].Items[4].Added {
		t.Error("added mark lost on restart")
	}

	time.Sleep(50 * time.Millisecond)

	links, _ = ad2.got()
	if len(links) != 0 {
		t.Fatalf("restart added %q", links)
	}

	if m2.Feeds()[0].Filter != `show .* 1080p` {
		t.Errorf("filter lost on restart: %q", m2.Feeds()[0].Filter)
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
			URL:    srv.URL + "/feed",
			Filter: "(",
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

	err = m.SetFilter(u, "[")
	if err == nil {
		t.Error("bad filter taken")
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
