package feed

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// An Item is one entry of a feed.
type Item struct {
	ID        string // the guid, else the link
	Title     string
	Link      string // a magnet link, an info hash, or the URL of a .torrent file
	Size      int64  // 0 when the feed does not say
	Published time.Time

	// filled in by Manager.Feeds
	Added   bool // added to bt from this feed
	Matches bool // a rule of the feed matches the title
	Rule    int  // the first rule that does, -1 for none
}

// Fields are matched by local name, so torrent:magnetURI, nyaa:infoHash and
// the like are found whatever their prefix.
type rssItem struct {
	Title     string `xml:"title"`
	Link      string `xml:"link"`
	GUID      string `xml:"guid"`
	PubDate   string `xml:"pubDate"`
	Date      string `xml:"date"` // dc:date, in RSS 1.0
	Enclosure []struct {
		URL    string `xml:"url,attr"`
		Type   string `xml:"type,attr"`
		Length string `xml:"length,attr"`
	} `xml:"enclosure"`
	MagnetURI     string `xml:"magnetURI"`
	InfoHash      string `xml:"infoHash"`
	ContentLength string `xml:"contentLength"`
}

type rssChannel struct {
	Title string    `xml:"title"`
	Items []rssItem `xml:"item"`
}

// rssDoc is RSS 2.0 (items in the channel) or RSS 1.0 (items beside it).
type rssDoc struct {
	Channel rssChannel `xml:"channel"`
	Items   []rssItem  `xml:"item"`
}

type atomLink struct {
	Href   string `xml:"href,attr"`
	Rel    string `xml:"rel,attr"`
	Type   string `xml:"type,attr"`
	Length string `xml:"length,attr"`
}

type atomEntry struct {
	Title     string     `xml:"title"`
	ID        string     `xml:"id"`
	Links     []atomLink `xml:"link"`
	Updated   string     `xml:"updated"`
	Published string     `xml:"published"`
	MagnetURI string     `xml:"magnetURI"`
	InfoHash  string     `xml:"infoHash"`
}

type atomDoc struct {
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

const torrentType = "application/x-bittorrent"

// Parse reads an RSS or Atom feed, returning its title and items. Items
// with nothing to download are left out.
func Parse(r io.Reader) (string, []Item, error) {
	d := xml.NewDecoder(r)
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charsetReader

	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return "", nil, errors.New("not an RSS or Atom feed")
		}

		if err != nil {
			return "", nil, err
		}

		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}

		switch start.Name.Local {
		case "rss", "RDF":
			var doc rssDoc

			err := d.DecodeElement(&doc, &start)
			if err != nil {
				return "", nil, err
			}

			return clean(doc.Channel.Title), rssItems(append(doc.Channel.Items, doc.Items...)), nil
		case "feed":
			var doc atomDoc

			err := d.DecodeElement(&doc, &start)
			if err != nil {
				return "", nil, err
			}

			return clean(doc.Title), atomItems(doc.Entries), nil
		default:
			return "", nil, fmt.Errorf("not an RSS or Atom feed (it starts with <%s>)", start.Name.Local)
		}
	}
}

func rssItems(in []rssItem) []Item {
	var out []Item

	for _, it := range in {
		var (
			link string
			size int64
		)

		// a .torrent file first: it has the whole torrent, where a magnet
		// link has to wait for peers to send the info
		for _, e := range it.Enclosure {
			if e.Type == torrentType || isTorrentURL(e.URL) || isMagnet(e.URL) {
				link = strings.TrimSpace(e.URL)
				size = number(e.Length)

				break
			}
		}

		if link == "" && isTorrentURL(it.Link) {
			link = strings.TrimSpace(it.Link)
		}

		link = firstOf(link, magnetOf(it.MagnetURI, it.InfoHash))

		if link == "" && isMagnet(it.Link) {
			link = strings.TrimSpace(it.Link)
		}

		// some feeds link only to a page; try the link anyway, as
		// trackers often serve the .torrent from a URL that does not say so
		if link == "" && isHTTP(it.Link) {
			link = strings.TrimSpace(it.Link)
		}

		if link == "" {
			continue
		}

		out = append(out, Item{
			ID:        firstOf(strings.TrimSpace(it.GUID), link),
			Title:     firstOf(clean(it.Title), link),
			Link:      link,
			Size:      firstOf(size, number(it.ContentLength)),
			Published: parseTime(firstOf(it.PubDate, it.Date)),
		})
	}

	return out
}

func atomItems(in []atomEntry) []Item {
	var out []Item

	for _, e := range in {
		var link, page string

		var size int64

		for _, l := range e.Links {
			switch {
			case l.Type == torrentType || isTorrentURL(l.Href) || isMagnet(l.Href):
				if link == "" {
					link = strings.TrimSpace(l.Href)
					size = number(l.Length)
				}
			case l.Rel == "" || l.Rel == "alternate":
				page = strings.TrimSpace(l.Href)
			}
		}

		link = firstOf(link, magnetOf(e.MagnetURI, e.InfoHash))

		if link == "" && isHTTP(page) {
			link = page
		}

		if link == "" {
			continue
		}

		out = append(out, Item{
			ID:        firstOf(strings.TrimSpace(e.ID), link),
			Title:     firstOf(clean(e.Title), link),
			Link:      link,
			Size:      size,
			Published: parseTime(firstOf(e.Published, e.Updated)),
		})
	}

	return out
}

func magnetOf(uri, hash string) string {
	uri = strings.TrimSpace(uri)
	if isMagnet(uri) {
		return uri
	}

	hash = strings.TrimSpace(hash)
	if len(hash) == 40 || len(hash) == 32 {
		return "magnet:?xt=urn:btih:" + hash
	}

	return ""
}

func isMagnet(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), "magnet:")
}

func isHTTP(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func isTorrentURL(s string) bool {
	if !isHTTP(s) {
		return false
	}

	path, _, _ := strings.Cut(strings.ToLower(s), "?")

	return strings.HasSuffix(path, ".torrent")
}

func firstOf[T comparable](vs ...T) T {
	var zero T

	for _, v := range vs {
		if v != zero {
			return v
		}
	}

	return zero
}

func number(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0
	}

	return n
}

// clean folds the runs of spaces and newlines feeds put in titles.
func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

var timeLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05 -0700",
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)

	for _, l := range timeLayouts {
		t, err := time.Parse(l, s)
		if err == nil {
			return t
		}
	}

	return time.Time{}
}

// charsetReader reads the Latin-1 and Windows-1252 feeds some older sites
// still serve; Go's decoder only knows UTF-8.
func charsetReader(charset string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return r, nil
	case "iso-8859-1", "latin1", "latin-1", "windows-1252", "cp1252":
		return &latin1Reader{
			r: r,
		}, nil
	}

	return nil, fmt.Errorf("feed is in %s, which is not supported", charset)
}

type latin1Reader struct {
	r   io.Reader
	buf []byte
}

func (l *latin1Reader) Read(p []byte) (int, error) {
	if len(l.buf) == 0 {
		in := make([]byte, max(1, len(p)/2))

		n, err := l.r.Read(in)
		for _, b := range in[:n] {
			l.buf = utf8.AppendRune(l.buf, rune(b))
		}

		if n == 0 {
			return 0, err
		}
	}

	n := copy(p, l.buf)
	l.buf = l.buf[n:]

	return n, nil
}
