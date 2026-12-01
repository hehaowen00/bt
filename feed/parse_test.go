package feed

import (
	"strings"
	"testing"
	"time"
)

func TestParseRSS(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torrent="http://xmlns.ezrss.it/0.1/" xmlns:nyaa="https://nyaa.si/xmlns/nyaa">
<channel>
  <title>  Some
    Tracker </title>
  <item>
    <title>Show S01E01 1080p</title>
    <link>https://example.org/view/1</link>
    <guid isPermaLink="false">id-1</guid>
    <pubDate>Tue, 01 Dec 2026 10:00:00 +0000</pubDate>
    <enclosure url="https://example.org/dl/1.torrent" type="application/x-bittorrent" length="123456"/>
  </item>
  <item>
    <title>Show S01E02 &amp; more</title>
    <link>https://example.org/view/2</link>
    <torrent:magnetURI>magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</torrent:magnetURI>
    <torrent:contentLength>999</torrent:contentLength>
  </item>
  <item>
    <title>Hash only</title>
    <nyaa:infoHash>bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb</nyaa:infoHash>
  </item>
  <item>
    <title>Link is the torrent</title>
    <link>https://example.org/get.torrent?id=4</link>
  </item>
  <item>
    <title>Nothing to download</title>
  </item>
</channel>
</rss>`

	title, items, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}

	if title != "Some Tracker" {
		t.Errorf("title %q", title)
	}

	want := []Item{
		{
			ID:        "id-1",
			Title:     "Show S01E01 1080p",
			Link:      "https://example.org/dl/1.torrent",
			Size:      123456,
			Published: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		},
		{
			ID:    "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Title: "Show S01E02 & more",
			Link:  "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Size:  999,
		},
		{
			ID:    "magnet:?xt=urn:btih:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Title: "Hash only",
			Link:  "magnet:?xt=urn:btih:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		},
		{
			ID:    "https://example.org/get.torrent?id=4",
			Title: "Link is the torrent",
			Link:  "https://example.org/get.torrent?id=4",
		},
	}

	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d: %+v", len(items), len(want), items)
	}

	for i := range want {
		if !items[i].Published.Equal(want[i].Published) {
			t.Errorf("item %d published %v, want %v", i, items[i].Published, want[i].Published)
		}

		items[i].Published = want[i].Published

		if items[i] != want[i] {
			t.Errorf("item %d:\n got %+v\nwant %+v", i, items[i], want[i])
		}
	}
}

func TestParseAtom(t *testing.T) {
	const doc = `<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Feed</title>
  <entry>
    <title>First</title>
    <id>urn:1</id>
    <updated>2026-11-30T08:00:00Z</updated>
    <link rel="alternate" href="https://example.org/1"/>
    <link rel="enclosure" type="application/x-bittorrent" href="https://example.org/1.torrent" length="42"/>
  </entry>
  <entry>
    <title>Page only</title>
    <id>urn:2</id>
    <link href="https://example.org/2"/>
  </entry>
</feed>`

	title, items, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}

	if title != "Atom Feed" || len(items) != 2 {
		t.Fatalf("got %q, %+v", title, items)
	}

	if items[0].Link != "https://example.org/1.torrent" || items[0].Size != 42 || items[0].ID != "urn:1" {
		t.Errorf("first: %+v", items[0])
	}

	if items[0].Published.IsZero() {
		t.Error("first: no time")
	}

	if items[1].Link != "https://example.org/2" {
		t.Errorf("second: %+v", items[1])
	}
}

func TestParseLatin1(t *testing.T) {
	doc := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><title>Caf\xe9</title>" +
		"<item><title>Cr\xe8me</title>" +
		"<link>magnet:?xt=urn:btih:" + strings.Repeat("c", 40) + "</link></item>" +
		"</channel></rss>"

	title, items, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}

	if title != "Café" || len(items) != 1 || items[0].Title != "Crème" {
		t.Fatalf("got %q, %+v", title, items)
	}
}

func TestParseNotAFeed(t *testing.T) {
	_, _, err := Parse(strings.NewReader("<html><body>hello</body></html>"))
	if err == nil {
		t.Fatal("an HTML page parsed as a feed")
	}

	_, _, err = Parse(strings.NewReader(""))
	if err == nil {
		t.Fatal("nothing parsed as a feed")
	}
}
