package app

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v2"

	"bt/feed"
)

// The Feeds tab: the feeds at the top, the rules of the one selected in the
// middle, and its items below, with the same keys for moving as the torrent
// list. Keys that make, change or delete act on the pane in focus.

const (
	paneFeeds = iota
	paneRules
	paneItems
	numPanes
)

type feedView struct {
	focus   int
	url     string // the feed selected, kept by URL as feeds come and go
	sel     [numPanes]int
	top     [numPanes]int
	rows    [numPanes]int // rows each pane showed
	y       [numPanes]int // the screen row of each pane's first row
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
			rows: [numPanes]int{1, 1, 1},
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
			fv.sel[paneFeeds] = i
		}
	}

	if len(infos) == 0 {
		fv.sel = [numPanes]int{}
		fv.url = ""

		return infos, nil
	}

	fv.sel[paneFeeds] = max(0, min(fv.sel[paneFeeds], len(infos)-1))

	cur := &infos[fv.sel[paneFeeds]]

	if cur.URL != fv.url {
		fv.url = cur.URL
		fv.sel[paneRules] = 0
		fv.sel[paneItems] = 0
		fv.top[paneRules] = 0
		fv.top[paneItems] = 0
	}

	fv.sel[paneRules] = max(0, min(fv.sel[paneRules], len(cur.Rules)-1))
	fv.sel[paneItems] = max(0, min(fv.sel[paneItems], len(cur.Items)-1))

	return infos, cur
}

// paneLen is how many rows the pane p holds.
func paneLen(p int, infos []feed.Info, cur *feed.Info) int {
	switch {
	case p == paneFeeds:
		return len(infos)
	case cur == nil:
		return 0
	case p == paneRules:
		return len(cur.Rules)
	}

	return len(cur.Items)
}

func (a *App) feedMove(n int) {
	fv := a.fv
	infos, cur := a.feedList()
	p := fv.focus
	l := paneLen(p, infos, cur)

	if l == 0 {
		return
	}

	fv.sel[p] = max(0, min(fv.sel[p]+n, l-1))

	if p == paneFeeds {
		fv.url = infos[fv.sel[p]].URL
		fv.sel[paneRules] = 0
		fv.sel[paneItems] = 0
		fv.top[paneRules] = 0
		fv.top[paneItems] = 0
	}
}

func (a *App) feedPage() int { return max(1, a.fv.rows[a.fv.focus]) }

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
				a.feedDelete()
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
		fv.focus = paneFeeds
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
	case tcell.KeyTab:
		fv.focus = (fv.focus + 1) % numPanes
	case tcell.KeyBacktab:
		fv.focus = (fv.focus + numPanes - 1) % numPanes
	case tcell.KeyEnter:
		switch fv.focus {
		case paneFeeds:
			fv.focus = paneRules
		case paneRules:
			a.askRule(true)
		case paneItems:
			a.addFeedItem()
		}
	case tcell.KeyDelete, tcell.KeyBackspace, tcell.KeyBackspace2:
		a.feedDelete()
	case tcell.KeyCtrlP:
		a.askCommand()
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
		if fv.focus == paneItems {
			a.addFeedItem()
		}
	case 'a':
		if fv.focus == paneFeeds {
			a.askFeedURL("")
		} else {
			a.askRule(false)
		}
	case 'e':
		a.askRule(true)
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
	case ':':
		a.askCommand()
	case '?':
		a.help = newHelp()
	case 'q':
		a.quit = true
	}
}

// feedDelete stops following the feed, or deletes the rule, in focus.
func (a *App) feedDelete() {
	switch a.fv.focus {
	case paneFeeds:
		a.askDropFeed()
	case paneRules:
		a.askDropRule()
	}
}

func (a *App) selectedItem() (*feed.Info, *feed.Item) {
	_, cur := a.feedList()
	if cur == nil || len(cur.Items) == 0 {
		return cur, nil
	}

	return cur, &cur.Items[a.fv.sel[paneItems]]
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

// askFeedURL follows a feed, then puts the focus on its rules.
func (a *App) askFeedURL(initial string) {
	p := &prompt{
		label: promptFeedURL,
		onSubmit: func(u string) {
			if u == "" {
				return
			}

			err := a.feeds.AddFeed(feed.Feed{
				URL: u,
			})
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			a.fv.url = u
			a.fv.focus = paneRules
			a.cmd.info(msgFeedAdded, u)
		},
	}
	p.edit.set(initial)
	a.cmd.ask(p)
}

// askRule asks for a rule's include pattern, exclude pattern and folder, in
// turn, then saves it: a new rule, or with edit the one selected.
func (a *App) askRule(edit bool) {
	_, cur := a.feedList()
	if cur == nil {
		a.cmd.error(errNoFeed)
		return
	}

	u := cur.URL
	i := -1

	var r feed.Rule

	if edit {
		if len(cur.Rules) == 0 {
			a.cmd.error(errNoRule)
			return
		}

		i = a.fv.sel[paneRules]
		r = cur.Rules[i]
	}

	save := func(r feed.Rule) {
		var err error

		if i < 0 {
			err = a.feeds.AddRule(u, r)
		} else {
			err = a.feeds.SetRule(u, i, r)
		}

		if err != nil {
			a.cmd.error("%v", err)
			return
		}

		a.fv.focus = paneRules

		if i < 0 {
			a.fv.sel[paneRules] = len(cur.Rules)
		}

		a.cmd.info(msgRuleSaved)
	}

	askDir := func() {
		p := &prompt{
			label:    promptRuleDir,
			complete: completeDir,
			onSubmit: func(dir string) {
				r.Dir = dir
				save(r)
			},
		}
		p.edit.set(r.Dir)
		a.cmd.ask(p)
	}

	askExclude := func() {
		p := &prompt{
			label: promptRuleExclude,
			onSubmit: func(exc string) {
				r.Exclude = exc

				err := feed.CheckRule(r)
				if err != nil {
					a.cmd.error("%v", err)
					return
				}

				askDir()
			},
		}
		p.edit.set(r.Exclude)
		a.cmd.ask(p)
	}

	p := &prompt{
		label: promptRuleInclude,
		onSubmit: func(inc string) {
			if inc == "" {
				return
			}

			r.Include = inc

			err := feed.CheckRule(feed.Rule{
				Include: inc,
			})
			if err != nil {
				a.cmd.error("%v", err)
				return
			}

			askExclude()
		},
	}
	p.edit.set(r.Include)
	a.cmd.ask(p)
}

func (a *App) askDropRule() {
	_, cur := a.feedList()
	if cur == nil || len(cur.Rules) == 0 {
		a.cmd.error(errNoRule)
		return
	}

	u := cur.URL
	i := a.fv.sel[paneRules]

	a.cmd.confirm(sprintf(promptRuleDrop, cur.Rules[i].Include), func() {
		a.do(a.feeds.RemoveRule(u, i), msgRuleRemoved)
	})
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
	pane := -1

	// a pane's title row counts as the pane
	for p := range numPanes {
		if y >= fv.y[p]-2 && y < fv.y[p]+fv.rows[p] {
			pane = p
		}
	}

	if pane < 0 {
		return
	}

	switch {
	case btn&(tcell.WheelUp|tcell.WheelDown) != 0:
		d := 3

		if btn&tcell.WheelUp != 0 {
			d = -3
		}

		fv.focus = pane
		a.feedMove(d)
	case !pressed || y < fv.y[pane]:
		if pressed {
			fv.focus = pane
		}
	default:
		r := fv.top[pane] + y - fv.y[pane]

		if fv.focus == pane && r == fv.sel[pane] {
			switch pane {
			case paneRules:
				a.askRule(true)
			case paneItems:
				a.addFeedItem()
			}

			return
		}

		fv.focus = pane
		a.feedMove(r - fv.sel[pane])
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
		title: colRules,
		w:     5,
		right: true,
		drop:  1,
	},
	{
		title: colUpdated,
		w:     24,
		drop:  3,
	},
}

var ruleCols = []column{
	{
		title: colInclude,
	},
	{
		title: colExclude,
		w:     20,
		drop:  2,
	},
	{
		title: colSaveIn,
		w:     24,
		drop:  1,
	},
	{
		title: colMatches,
		w:     7,
		right: true,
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
	infos, cur := a.feedList()

	nRules := 0

	if cur != nil {
		nRules = len(cur.Rules)
	}

	feedsH := min(max(5, len(infos)+3), cv.h/4)
	rulesH := min(max(4, nRules+3), cv.h/4)

	if cv.h < 20 {
		feedsH = cv.h / 3
		rulesH = cv.h / 3
	}

	a.drawFeedList(cv.sub(0, 0, cv.w, feedsH), infos)
	a.drawRules(cv.sub(0, feedsH, cv.w, rulesH), cur)
	a.drawItems(cv.sub(0, feedsH+rulesH, cv.w, cv.h-feedsH-rulesH), cur)
}

// pane draws a pane's box and table: an empty message, or the header and
// the rows, drawn by row. It keeps where the rows went, for the mouse.
func (a *App) pane(cv canvas, p int, title, right string, n int, empty string, cols []column,
	row func(cv canvas, y, i int, cols []column, base tcell.Style),
) {
	fv := a.fv
	focused := fv.focus == p
	fv.rows[p] = 0

	in := cv.box(title, right, focused)
	if in.h < 1 {
		return
	}

	in = in.sub(1, 0, in.w-2, in.h)

	if n == 0 {
		in.textMax(max(0, (in.w-width(empty))/2), (in.h-1)/2, in.w, empty, stBold)
		return
	}

	if in.h < 2 {
		return
	}

	cols = fit(cols, in.w, 20)
	drawHeader(in, cols)

	rows := in.sub(0, 1, in.w, in.h-1)
	fv.y[p] = rows.y
	fv.rows[p] = rows.h
	fv.top[p] = scroll(fv.top[p], fv.sel[p], rows.h, n)

	for y := range rows.h {
		i := fv.top[p] + y
		if i >= n {
			break
		}

		row(rows, y, i, cols, a.rowStyle(rows, y, i == fv.sel[p], focused))
	}
}

func (a *App) drawFeedList(cv canvas, infos []feed.Info) {
	a.pane(cv, paneFeeds, strFeeds, fmt.Sprint(len(infos)), len(infos), strNoFeeds, feedCols,
		func(cv canvas, y, i int, cols []column, base tcell.Style) {
			f := infos[i]
			x := 0

			for _, c := range cols {
				switch c.title {
				case colName:
					cv.textMax(x, y, c.w, f.Label(), base)
				case colItems:
					cv.right(x, y, c.w, fmt.Sprint(len(f.Items)), base)
				case colRules:
					cv.right(x, y, c.w, fmt.Sprint(len(f.Rules)), base)
				case colUpdated:
					s, st := feedStatus(f, base)
					cv.textMax(x, y, c.w, s, st)
				}

				x += c.w + 1
			}
		})
}

func (a *App) drawRules(cv canvas, cur *feed.Info) {
	if cur == nil {
		a.pane(cv, paneRules, strRules, "", 0, strNoneChosenFeed, ruleCols, nil)
		return
	}

	// how many items in the feed each rule is the first to match
	matches := make([]int, len(cur.Rules))

	for _, it := range cur.Items {
		if it.Rule >= 0 && it.Rule < len(matches) {
			matches[it.Rule]++
		}
	}

	a.pane(cv, paneRules, strRules, strRulesHint, len(cur.Rules), strNoRules, ruleCols,
		func(cv canvas, y, i int, cols []column, base tcell.Style) {
			r := cur.Rules[i]
			x := 0

			for _, c := range cols {
				switch c.title {
				case colInclude:
					cv.textMax(x, y, c.w, r.Include, base)
				case colExclude:
					cv.textMax(x, y, c.w, r.Exclude, base)
				case colSaveIn:
					if r.Dir == "" {
						cv.textMax(x, y, c.w, strDefaultDir, pick(base != stNormal, base, stDim))
					} else {
						cv.textMax(x, y, c.w, truncateLeft(displayPath(expandHome(r.Dir)), c.w), base)
					}
				case colMatches:
					cv.right(x, y, c.w, fmt.Sprint(matches[i]), base)
				}

				x += c.w + 1
			}
		})
}

func (a *App) drawItems(cv canvas, cur *feed.Info) {
	if cur == nil {
		a.pane(cv, paneItems, strItems, "", 0, strNoItems, itemCols, nil)
		return
	}

	empty := strNoItems

	switch {
	case cur.Fetching:
		empty = strFetching
	case cur.Err != "":
		empty = cur.Err
	}

	a.pane(cv, paneItems, cur.Label(), fmt.Sprint(len(cur.Items)), len(cur.Items), empty, itemCols,
		func(cv canvas, y, i int, cols []column, base tcell.Style) {
			a.drawItem(cv, y, cols, cur.Items[i], base)
		})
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

func (a *App) drawItem(cv canvas, y int, cols []column, it feed.Item, base tcell.Style) {
	sel := base != stNormal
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

// truncateLeft keeps the end of s, which for a path is the part that says
// most, putting … where the start was cut.
func truncateLeft(s string, w int) string {
	if width(s) <= w || w < 1 {
		return s
	}

	r := []rune(s)
	for len(r) > 0 && width(string(r))+1 > w {
		r = r[1:]
	}

	return "…" + string(r)
}
