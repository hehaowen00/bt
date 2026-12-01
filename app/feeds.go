package app

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v2"

	"bt/feed"
)

// The feeds view, over the whole screen like the browser: the feeds at the
// top, the items of the one selected below, and the same keys for moving as
// the torrent list.

const (
	focusFeeds = iota
	focusItems
)

type feedView struct {
	focus   int
	url     string // the feed selected, kept by URL as feeds come and go
	sel     int
	top     int
	isel    int
	itop    int
	rows    int
	irows   int
	listY   int
	itemY   int
	pending rune
}

type eventFeeds struct{ tcell.EventTime }

// FeedsChanged redraws for news from the feeds, from any goroutine.
func (a *App) FeedsChanged() {
	ev := &eventFeeds{}
	ev.SetEventNow()
	_ = a.s.PostEvent(ev)
}

func (a *App) openFeeds() {
	if a.feeds == nil {
		a.cmd.error(errNoFeeds)
		return
	}

	if a.fv == nil {
		a.fv = &feedView{
			rows:  1,
			irows: 1,
		}
	}

	a.page = pageFeeds
}

// feedList is the feeds as they stand, with the selection moved to follow
// the selected feed, and the selected one, or nil.
func (a *App) feedList() ([]feed.Info, *feed.Info) {
	fv := a.fv
	infos := a.feeds.Feeds()

	for i, f := range infos {
		if f.URL == fv.url {
			fv.sel = i
		}
	}

	if len(infos) == 0 {
		fv.sel = 0
		fv.url = ""

		return infos, nil
	}

	fv.sel = max(0, min(fv.sel, len(infos)-1))

	if infos[fv.sel].URL != fv.url {
		fv.url = infos[fv.sel].URL
		fv.isel = 0
		fv.itop = 0
	}

	cur := &infos[fv.sel]
	fv.isel = max(0, min(fv.isel, len(cur.Items)-1))

	return infos, cur
}

func (a *App) feedMove(n int) {
	fv := a.fv
	infos, cur := a.feedList()

	if fv.focus == focusFeeds {
		if len(infos) > 0 {
			fv.sel = max(0, min(fv.sel+n, len(infos)-1))
			fv.url = infos[fv.sel].URL
			fv.isel = 0
			fv.itop = 0
		}

		return
	}

	if cur != nil && len(cur.Items) > 0 {
		fv.isel = max(0, min(fv.isel+n, len(cur.Items)-1))
	}
}

func (a *App) feedPage() int {
	if a.fv.focus == focusFeeds {
		return max(1, a.fv.rows)
	}

	return max(1, a.fv.irows)
}

func (a *App) feedKey(ev *tcell.EventKey) {
	fv := a.fv

	if fv.pending != 0 {
		p := fv.pending
		fv.pending = 0

		if ev.Key() == tcell.KeyRune {
			if a.pageChord(p, ev.Rune()) {
				return
			}

			switch string([]rune{p, ev.Rune()}) {
			case "gg":
				a.feedMove(-1 << 30)
			case "dd":
				a.askDropFeed()
			case "yy":
				a.copyItemLink()
			}
		}

		return
	}

	switch ev.Key() {
	case tcell.KeyCtrlC:
		a.quit = true
	case tcell.KeyEscape:
		fv.focus = focusFeeds
	case tcell.KeyDown:
		a.feedMove(1)
	case tcell.KeyUp:
		a.feedMove(-1)
	case tcell.KeyPgDn:
		a.feedMove(a.feedPage())
	case tcell.KeyPgUp:
		a.feedMove(-a.feedPage())
	case tcell.KeyCtrlD:
		a.feedMove(a.feedPage() / 2)
	case tcell.KeyCtrlU:
		a.feedMove(-a.feedPage() / 2)
	case tcell.KeyHome:
		a.feedMove(-1 << 30)
	case tcell.KeyEnd:
		a.feedMove(1 << 30)
	case tcell.KeyTab, tcell.KeyBacktab:
		fv.focus = 1 - fv.focus
	case tcell.KeyEnter:
		if fv.focus == focusFeeds {
			fv.focus = focusItems
		} else {
			a.addFeedItem()
		}
	case tcell.KeyDelete, tcell.KeyBackspace, tcell.KeyBackspace2:
		a.askDropFeed()
	case tcell.KeyF1:
		a.help = newHelp()
	case tcell.KeyRune:
		a.feedRune(ev.Rune())
	}
}

func (a *App) feedRune(r rune) {
	fv := a.fv

	switch r {
	case 'j':
		a.feedMove(1)
	case 'k':
		a.feedMove(-1)
	case 'G':
		a.feedMove(1 << 30)
	case 'g', 'd', 'y':
		fv.pending = r
	case ' ':
		if fv.focus == focusItems {
			a.addFeedItem()
		}
	case 'a':
		a.askFeedURL("")
	case 'e':
		a.askFeedFilter()
	case 'n':
		a.askFeedName()
	case 'r':
		_, cur := a.feedList()
		if cur == nil {
			a.cmd.error(errNoFeed)
			return
		}

		a.feeds.Refresh(cur.URL)
		a.cmd.info(msgRefreshing, cur.Label())
	case 'R':
		a.feeds.Refresh("")
		a.cmd.info(msgRefreshAll)
	case 'c':
		a.copyItemLink()
	case '?':
		a.help = newHelp()
	case 'q':
		a.quit = true
	}
}

func (a *App) selectedItem() (*feed.Info, *feed.Item) {
	_, cur := a.feedList()
	if cur == nil || len(cur.Items) == 0 {
		return cur, nil
	}

	return cur, &cur.Items[a.fv.isel]
}

func (a *App) addFeedItem() {
	f, it := a.selectedItem()
	if it == nil {
		a.cmd.error(errNoItem)
		return
	}

	a.feeds.AddItem(f.URL, it.ID)
	a.cmd.info(msgAddingItem, it.Title)
}

func (a *App) copyItemLink() {
	_, it := a.selectedItem()
	if it == nil {
		a.cmd.error(errNoItem)
		return
	}

	a.copyText(it.Link)
	a.cmd.info(msgCopiedLink)
}

// askFeedURL follows a feed: its URL, then the filter that adds new items.
func (a *App) askFeedURL(initial string) {
	p := &prompt{
		label: promptFeedURL,
		onSubmit: func(u string) {
			if u == "" {
				return
			}

			err := feed.CheckURL(u)
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			a.askNewFeedFilter(u)
		},
	}
	p.edit.set(initial)
	a.cmd.ask(p)
}

func (a *App) askNewFeedFilter(u string) {
	a.cmd.ask(&prompt{
		label: promptFeedRule,
		onSubmit: func(filter string) {
			err := a.feeds.AddFeed(feed.Feed{
				URL:    u,
				Filter: filter,
			})
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			a.fv.url = u
			a.fv.focus = focusFeeds
			a.cmd.info(msgFeedAdded, u)
		},
	})
}

func (a *App) askFeedFilter() {
	_, cur := a.feedList()
	if cur == nil {
		a.cmd.error(errNoFeed)
		return
	}

	u := cur.URL
	label := cur.Label()
	p := &prompt{
		label: promptFeedRule,
		onSubmit: func(filter string) {
			err := a.feeds.SetFilter(u, filter)
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			if filter == "" {
				a.cmd.info(msgFeedNoRule, label)
			} else {
				a.cmd.info(msgFeedRule, label, filter)
			}
		},
	}
	p.edit.set(cur.Filter)
	a.cmd.ask(p)
}

func (a *App) askFeedName() {
	_, cur := a.feedList()
	if cur == nil {
		a.cmd.error(errNoFeed)
		return
	}

	u := cur.URL
	p := &prompt{
		label: promptFeedName,
		onSubmit: func(name string) {
			err := a.feeds.SetName(u, name)
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			a.cmd.info(msgFeedRenamed, a.feedLabel(u))
		},
	}
	p.edit.set(cur.Name)
	a.cmd.ask(p)
}

func (a *App) feedLabel(u string) string {
	for _, f := range a.feeds.Feeds() {
		if f.URL == u {
			return f.Label()
		}
	}

	return u
}

func (a *App) askDropFeed() {
	_, cur := a.feedList()
	if cur == nil {
		a.cmd.error(errNoFeed)
		return
	}

	u := cur.URL
	label := cur.Label()

	a.cmd.confirm(sprintf(promptFeedDrop, label), func() {
		err := a.feeds.Remove(u)
		if err != nil {
			a.cmd.error("%v", err)
			return
		}

		a.cmd.info(msgFeedRemoved, label)
	})
}

func (a *App) feedMouse(btn tcell.ButtonMask, pressed bool, y int) {
	fv := a.fv
	inFeeds := y >= fv.listY-1 && y < fv.listY+fv.rows
	inItems := y >= fv.itemY-1 && y < fv.itemY+fv.irows

	switch {
	case btn&(tcell.WheelUp|tcell.WheelDown) != 0:
		d := 3

		if btn&tcell.WheelUp != 0 {
			d = -3
		}

		switch {
		case inFeeds:
			fv.focus = focusFeeds
		case inItems:
			fv.focus = focusItems
		}

		a.feedMove(d)
	case !pressed:
		return
	case inFeeds && y >= fv.listY:
		fv.focus = focusFeeds
		a.feedMove(fv.top + y - fv.listY - fv.sel)
	case inItems && y >= fv.itemY:
		r := fv.itop + y - fv.itemY
		if fv.focus == focusItems && r == fv.isel {
			a.addFeedItem()
			return
		}

		fv.focus = focusItems
		a.feedMove(r - fv.isel)
	}
}

var feedCols = []column{
	{
		title: colName,
	},
	{
		title: colItems,
		w:     5,
		right: true,
		drop:  2,
	},
	{
		title: colFilter,
		w:     24,
		drop:  1,
	},
	{
		title: colUpdated,
		w:     24,
		drop:  3,
	},
}

var itemCols = []column{
	{
		title: colTitle,
	},
	{
		title: colSize,
		w:     9,
		right: true,
		drop:  2,
	},
	{
		title: colPosted,
		w:     16,
		drop:  1,
	},
	{
		title: colStatus,
		w:     7,
		drop:  3,
	},
}

func (a *App) drawFeeds(cv canvas) {
	fv := a.fv
	infos, cur := a.feedList()

	feedsH := min(max(5, len(infos)+3), cv.h/3)

	if cv.h < 12 {
		feedsH = cv.h / 2
	}

	a.drawFeedList(cv.sub(0, 0, cv.w, feedsH), infos)

	title := strItems
	right := ""

	if cur != nil {
		title = cur.Label()
		right = strNoFilter

		if cur.Filter != "" {
			right = sprintf(strFilterLabel, cur.Filter)
		}
	}

	in := cv.sub(0, feedsH, cv.w, cv.h-feedsH).box(title, right, fv.focus == focusItems)
	if in.h < 2 {
		fv.irows = 1
		return
	}

	in = in.sub(1, 0, in.w-2, in.h)

	if cur == nil || len(cur.Items) == 0 {
		msg := strNoItems

		switch {
		case cur != nil && cur.Fetching:
			msg = strFetching
		case cur != nil && cur.Err != "":
			msg = cur.Err
		}

		in.textMax(max(0, (in.w-width(msg))/2), in.h/2, in.w, msg, stBold)
		fv.irows = 1

		return
	}

	cols := fit(itemCols, in.w, 20)
	drawHeader(in, cols)

	rows := in.sub(0, 1, in.w, in.h-1)
	fv.itemY = rows.y
	fv.irows = max(1, rows.h)
	fv.itop = scroll(fv.itop, fv.isel, rows.h, len(cur.Items))

	for y := range rows.h {
		r := fv.itop + y
		if r >= len(cur.Items) {
			break
		}

		a.drawItem(rows, y, cols, cur.Items[r], r == fv.isel)
	}
}

func (a *App) drawFeedList(cv canvas, infos []feed.Info) {
	fv := a.fv

	in := cv.box(strFeeds, fmt.Sprint(len(infos)), fv.focus == focusFeeds)
	if in.h < 2 {
		fv.rows = 1
		return
	}

	in = in.sub(1, 0, in.w-2, in.h)

	if len(infos) == 0 {
		in.text(max(0, (in.w-width(strNoFeeds))/2), in.h/2, strNoFeeds, stBold)
		fv.rows = 1

		return
	}

	cols := fit(feedCols, in.w, 20)
	drawHeader(in, cols)

	rows := in.sub(0, 1, in.w, in.h-1)
	fv.listY = rows.y
	fv.rows = max(1, rows.h)
	fv.top = scroll(fv.top, fv.sel, rows.h, len(infos))

	for y := range rows.h {
		r := fv.top + y
		if r >= len(infos) {
			break
		}

		f := infos[r]
		base := a.rowStyle(rows, y, r == fv.sel, fv.focus == focusFeeds)
		x := 0

		for _, c := range cols {
			switch c.title {
			case colName:
				rows.textMax(x, y, c.w, f.Label(), base)
			case colItems:
				rows.right(x, y, c.w, fmt.Sprint(len(f.Items)), base)
			case colFilter:
				rows.textMax(x, y, c.w, f.Filter, base)
			case colUpdated:
				s, st := feedStatus(f, base)
				rows.textMax(x, y, c.w, s, st)
			}

			x += c.w + 1
		}
	}
}

func feedStatus(f feed.Info, base tcell.Style) (string, tcell.Style) {
	st := func(s tcell.Style) tcell.Style {
		if base == stSelected {
			return base
		}

		return s
	}

	switch {
	case f.Fetching:
		return strFetching, st(stWarn)
	case f.Err != "":
		return f.Err, st(stError)
	case f.Updated.IsZero():
		return "", base
	}

	return browseTime(f.Updated), st(stDim)
}

// rowStyle fills the selected row and returns the style for its cells.
func (a *App) rowStyle(cv canvas, y int, sel, focused bool) tcell.Style {
	if !sel {
		return stNormal
	}

	base := stSelected

	if !focused {
		base = stBold.Reverse(false).Underline(true)
	}

	cv.fillRow(0, y, base)

	return base
}

func (a *App) drawItem(cv canvas, y int, cols []column, it feed.Item, sel bool) {
	base := a.rowStyle(cv, y, sel, a.fv.focus == focusItems)
	title := base

	if it.Matches && !sel {
		title = stAccent
	}

	x := 0

	for _, c := range cols {
		switch c.title {
		case colTitle:
			cv.textMax(x, y, c.w, it.Title, title)
		case colSize:
			if it.Size > 0 {
				cv.right(x, y, c.w, size(it.Size), base)
			}
		case colPosted:
			if !it.Published.IsZero() {
				cv.textMax(x, y, c.w, it.Published.In(time.Local).Format("2006-01-02 15:04"), base)
			}
		case colStatus:
			switch {
			case it.Added:
				cv.textMax(x, y, c.w, strAdded, pick(sel, base, stOK))
			case it.Matches:
				cv.textMax(x, y, c.w, strMatches, pick(sel, base, stAccent))
			}
		}

		x += c.w + 1
	}
}

func pick(sel bool, base, other tcell.Style) tcell.Style {
	if sel {
		return base
	}

	return other
}
