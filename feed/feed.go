// Package feed follows RSS and Atom feeds of torrents: it fetches them on a
// timer, lists their items, and adds the items its rules pick, both those in
// a feed when a rule is made and those that appear later.
package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultInterval is how often every feed is fetched again.
	DefaultInterval = 30 * time.Minute

	maxFeed    = 8 << 20  // bytes of feed read
	maxTorrent = 16 << 20 // bytes of .torrent file read
	maxSeen    = 2000     // item IDs remembered per feed, beyond those in it now
	userAgent  = "bt (BitTorrent client)"
)

// Adder adds torrents; *torrent.Session is one.
type Adder interface {
	Add(src, dir string) (string, error)
	AddData(data []byte, dir string) (string, error)
}

type Config struct {
	Path     string // where the feeds are kept; "" keeps nothing
	Adder    Adder
	Interval time.Duration // 0 for DefaultInterval

	// Notify reports torrents added, and failures, from the manager's
	// goroutines.
	Notify func(name, msg string, isErr bool)

	// Changed is called, from the manager's goroutines, when what Feeds
	// returns has changed.
	Changed func()

	Client *http.Client // nil for one with a 30 s timeout
}

// A Feed is what the user set up.
type Feed struct {
	URL   string `json:"url"`
	Name  string `json:"name,omitempty"`
	Rules []Rule `json:"rules,omitempty"` // none adds nothing by itself
}

// Info is a feed as it stands, for showing.
type Info struct {
	Feed

	Title    string // what the feed calls itself
	Updated  time.Time
	Err      string
	Fetching bool
	Items    []Item
}

// Label is the name the user gave, else the feed's own title, else its URL.
func (i Info) Label() string { return firstOf(i.Name, i.Title, i.URL) }

type feedState struct {
	Feed

	rules    []*compiledRule
	pending  []*compiledRule // rules made before the first fetch, to apply after it
	primed   bool            // fetched once ever: later items are new
	fetched  bool            // fetched since bt started: items is the feed
	seen     []string        // item IDs, newest first
	added    map[string]bool
	adding   map[string]bool
	title    string
	items    []Item
	updated  time.Time
	err      string
	fetching bool
}

func (f *feedState) label() string { return firstOf(f.Name, f.title, f.URL) }

func newFeedState(f Feed, rules []*compiledRule) *feedState {
	fs := &feedState{
		Feed:   f,
		rules:  rules,
		added:  map[string]bool{},
		adding: map[string]bool{},
	}
	fs.syncRules()

	return fs
}

type savedFeed struct {
	Feed

	Filter string   `json:"filter,omitempty"` // before rules: one include pattern
	Title  string   `json:"title,omitempty"`
	Primed bool     `json:"primed,omitempty"`
	Seen   []string `json:"seen,omitempty"`
	Added  []string `json:"added,omitempty"`
}

type Manager struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	kick   chan string // a URL to fetch now, "" for all

	mu    sync.Mutex
	feeds []*feedState
}

// New loads the feeds kept at cfg.Path and starts fetching them.
func New(cfg Config) (*Manager, error) {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}

	if cfg.Client == nil {
		cfg.Client = &http.Client{
			Timeout: 30 * time.Second,
		}
	}

	if cfg.Notify == nil {
		cfg.Notify = func(string, string, bool) {}
	}

	if cfg.Changed == nil {
		cfg.Changed = func() {}
	}

	m := &Manager{
		cfg:  cfg,
		kick: make(chan string, 16),
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())

	err := m.load()

	m.wg.Add(1)

	go m.loop()

	return m, err
}

// Close stops fetching and waits for fetches under way.
func (m *Manager) Close() {
	m.cancel()
	m.wg.Wait()
}

func (m *Manager) loop() {
	defer m.wg.Done()

	t := time.NewTicker(m.cfg.Interval)
	defer t.Stop()

	m.fetchAll()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
			m.fetchAll()
		case u := <-m.kick:
			if u == "" {
				m.fetchAll()
			} else {
				m.goFetch(u)
			}
		}
	}
}

func (m *Manager) fetchAll() {
	m.mu.Lock()

	urls := make([]string, len(m.feeds))

	for i, f := range m.feeds {
		urls[i] = f.URL
	}

	m.mu.Unlock()

	for _, u := range urls {
		m.goFetch(u)
	}
}

func (m *Manager) goFetch(u string) {
	m.mu.Lock()

	f := m.find(u)
	if f == nil || f.fetching {
		m.mu.Unlock()
		return
	}

	f.fetching = true
	m.mu.Unlock()
	m.cfg.Changed()

	m.wg.Add(1)

	go func() {
		defer m.wg.Done()

		m.fetch(u)
	}()
}

// Refresh fetches the feed at u now, or every feed for "".
func (m *Manager) Refresh(u string) {
	select {
	case m.kick <- u:
	default:
	}
}

func (m *Manager) find(u string) *feedState {
	for _, f := range m.feeds {
		if f.URL == u {
			return f
		}
	}

	return nil
}

// Feeds is every feed, in the order added, with its latest items.
func (m *Manager) Feeds() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]Info, len(m.feeds))

	for i, f := range m.feeds {
		items := slices.Clone(f.items)

		for j := range items {
			items[j].Added = f.added[items[j].ID]
			items[j].Rule = -1

			for k, r := range f.rules {
				if r.matches(items[j].Title) {
					items[j].Rule = k
					items[j].Matches = true

					break
				}
			}
		}

		out[i] = Info{
			Feed: Feed{
				URL:   f.URL,
				Name:  f.Name,
				Rules: slices.Clone(f.Rules),
			},
			Title:    f.title,
			Updated:  f.updated,
			Err:      f.err,
			Fetching: f.fetching,
			Items:    items,
		}
	}

	return out
}

// CheckURL reports whether u can be a feed's address.
func CheckURL(u string) error {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return fmt.Errorf("%s is not an http or https URL", u)
	}

	return nil
}

// AddFeed follows a new feed. Once it is fetched, the items its rules match
// are added, as with any new rule.
func (m *Manager) AddFeed(f Feed) error {
	f.URL = strings.TrimSpace(f.URL)

	err := CheckURL(f.URL)
	if err != nil {
		return err
	}

	rules := make([]*compiledRule, len(f.Rules))

	for i, r := range f.Rules {
		rules[i], err = compileRule(r)
		if err != nil {
			return err
		}
	}

	m.mu.Lock()

	if m.find(f.URL) != nil {
		m.mu.Unlock()
		return fmt.Errorf("already following %s", f.URL)
	}

	fs := newFeedState(f, rules)
	fs.pending = rules
	m.feeds = append(m.feeds, fs)
	m.saveLocked()
	m.mu.Unlock()

	m.cfg.Changed()
	m.Refresh(f.URL)

	return nil
}

// SetName changes the name of the feed at u; "" uses the feed's own title.
func (m *Manager) SetName(u, name string) error {
	return m.update(u, func(f *feedState) {
		f.Name = strings.TrimSpace(name)
	})
}

func (m *Manager) update(u string, change func(*feedState)) error {
	m.mu.Lock()

	f := m.find(u)
	if f == nil {
		m.mu.Unlock()
		return fmt.Errorf("not following %s", u)
	}

	change(f)
	m.saveLocked()
	m.mu.Unlock()
	m.cfg.Changed()

	return nil
}

// Remove stops following the feed at u. Torrents it added stay.
func (m *Manager) Remove(u string) error {
	m.mu.Lock()

	i := slices.IndexFunc(m.feeds, func(f *feedState) bool {
		return f.URL == u
	})
	if i < 0 {
		m.mu.Unlock()
		return fmt.Errorf("not following %s", u)
	}

	m.feeds = slices.Delete(m.feeds, i, i+1)
	m.saveLocked()
	m.mu.Unlock()
	m.cfg.Changed()

	return nil
}

// AddItem adds the item with the given ID from the feed at u, in the
// background, and reports how it went through Notify. It is saved where
// the first rule that matches it says, if one does.
func (m *Manager) AddItem(u, id string) {
	m.mu.Lock()

	f := m.find(u)
	if f == nil {
		m.mu.Unlock()
		return
	}

	i := slices.IndexFunc(f.items, func(it Item) bool {
		return it.ID == id
	})
	if i < 0 {
		m.mu.Unlock()
		return
	}

	it := f.items[i]

	if f.adding[it.ID] {
		m.mu.Unlock()
		return
	}

	dir := ""

	r := f.match(it.Title)
	if r != nil {
		dir = r.Dir
	}

	m.startLocked(f, []job{
		{
			item: it,
			dir:  dir,
		},
	})
	m.mu.Unlock()
}

func (m *Manager) addItem(u, label string, j job) {
	it := j.item
	name, err := m.addLink(it.Link, j.dir)

	m.mu.Lock()

	f := m.find(u)
	if f != nil {
		delete(f.adding, it.ID)

		if err == nil {
			f.added[it.ID] = true
			m.saveLocked()
		}
	}

	m.mu.Unlock()
	m.cfg.Changed()

	if err != nil {
		m.cfg.Notify(label, fmt.Sprintf("could not add %s: %v", it.Title, err), true)
		return
	}

	if j.auto {
		m.cfg.Notify(label, "matched and added "+name, false)
	} else {
		m.cfg.Notify(label, "added "+name, false)
	}
}

// errMagnet carries a magnet link a .torrent URL redirected to.
type errMagnet struct{ link string }

func (e errMagnet) Error() string { return "redirected to a magnet link" }

func (m *Manager) addLink(link, dir string) (string, error) {
	if !isHTTP(link) {
		return m.cfg.Adder.Add(link, dir)
	}

	client := *m.cfg.Client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme == "magnet" {
			return errMagnet{
				link: req.URL.String(),
			}
		}

		if len(via) >= 10 {
			return errors.New("too many redirects")
		}

		return nil
	}

	data, err := m.get(&client, link, maxTorrent)

	var em errMagnet

	if errors.As(err, &em) {
		return m.cfg.Adder.Add(em.link, dir)
	}

	if err != nil {
		return "", err
	}

	name, err := m.cfg.Adder.AddData(data, dir)
	if err != nil {
		return "", fmt.Errorf("%s did not give a .torrent file: %w", link, err)
	}

	return name, nil
}

func (m *Manager) get(client *http.Client, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(m.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is over %d MiB", u, limit>>20)
	}

	return data, nil
}

// fetch reads the feed at u, keeps its items, and adds the new ones the
// rules match, and every match of a rule made before the first fetch.
func (m *Manager) fetch(u string) {
	data, err := m.get(m.cfg.Client, u, maxFeed)

	var (
		title string
		items []Item
	)

	if err == nil {
		title, items, err = Parse(bytes.NewReader(data))
	}

	if m.ctx.Err() != nil {
		return
	}

	m.mu.Lock()

	f := m.find(u)
	if f == nil {
		m.mu.Unlock()
		m.cfg.Changed()

		return
	}

	f.fetching = false

	if err != nil {
		f.err = err.Error()
		m.mu.Unlock()
		m.cfg.Changed()

		return
	}

	f.err = ""
	f.title = title
	f.items = items
	f.updated = time.Now()

	var jobs []job

	taken := map[string]bool{}
	take := func(js []job) {
		for _, j := range js {
			if !taken[j.item.ID] {
				taken[j.item.ID] = true
				jobs = append(jobs, j)
			}
		}
	}

	for _, r := range f.pending {
		if slices.Contains(f.rules, r) {
			take(f.jobsFor(r, false))
		}
	}

	if f.primed {
		for _, r := range f.rules {
			take(f.jobsFor(r, true))
		}
	}

	f.pending = nil
	f.primed = true
	f.fetched = true
	f.seen = remember(f.seen, items)
	m.saveLocked()
	m.startLocked(f, jobs)
	m.mu.Unlock()
	m.cfg.Changed()
}

// remember puts the IDs of items first in seen, keeping maxSeen of the
// older ones after them.
func remember(seen []string, items []Item) []string {
	out := make([]string, 0, len(items)+len(seen))
	in := map[string]bool{}

	for _, it := range items {
		if !in[it.ID] {
			in[it.ID] = true
			out = append(out, it.ID)
		}
	}

	kept := 0

	for _, id := range seen {
		if kept == maxSeen {
			break
		}

		if !in[id] {
			in[id] = true
			out = append(out, id)
			kept++
		}
	}

	return out
}

func (m *Manager) load() error {
	if m.cfg.Path == "" {
		return nil
	}

	data, err := os.ReadFile(m.cfg.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	var saved []savedFeed

	err = json.Unmarshal(data, &saved)
	if err != nil {
		return fmt.Errorf("%s: %w", m.cfg.Path, err)
	}

	var bad []string

	for _, s := range saved {
		// a filter from before rules is the feed's first rule
		if s.Filter != "" && len(s.Rules) == 0 {
			s.Rules = []Rule{
				{
					Include: s.Filter,
				},
			}
		}

		var rules []*compiledRule

		for _, r := range s.Rules {
			cr, err := compileRule(r)
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s (%s)", s.URL, r.Include))
				continue
			}

			rules = append(rules, cr)
		}

		f := newFeedState(s.Feed, rules)
		f.title = s.Title
		f.primed = s.Primed
		f.seen = s.Seen

		for _, id := range s.Added {
			f.added[id] = true
		}

		m.feeds = append(m.feeds, f)
	}

	if len(bad) > 0 {
		return fmt.Errorf("rules dropped, as they do not compile: %s", strings.Join(bad, ", "))
	}

	return nil
}

// saveLocked writes the feeds out; m.mu is held.
func (m *Manager) saveLocked() {
	if m.cfg.Path == "" {
		return
	}

	saved := make([]savedFeed, len(m.feeds))

	for i, f := range m.feeds {
		// only the added items still remembered as seen are worth keeping
		var added []string

		for _, id := range f.seen {
			if f.added[id] {
				added = append(added, id)
			}
		}

		saved[i] = savedFeed{
			Feed:   f.Feed,
			Title:  f.title,
			Primed: f.primed,
			Seen:   f.seen,
			Added:  added,
		}
	}

	data, err := json.MarshalIndent(saved, "", "\t")
	if err == nil {
		err = writeFile(m.cfg.Path, data)
	}

	if err != nil {
		m.cfg.Notify("feeds", "could not save: "+err.Error(), true)
	}
}

// writeFile replaces path whole or not at all.
func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)

	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}

	defer os.Remove(tmp.Name())

	_, err = tmp.Write(data)

	closeErr := tmp.Close()

	if err != nil {
		return err
	}

	if closeErr != nil {
		return closeErr
	}

	return os.Rename(tmp.Name(), path)
}
