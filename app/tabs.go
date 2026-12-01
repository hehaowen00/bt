package app

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
)

// The pages, a tab each along the top row: the torrents, and the feeds when
// there are feeds.

const (
	pageTorrents = iota
	pageFeeds
	numPages
)

var pageNames = [numPages]string{strTorrents, strFeeds}

// pages is how many pages there are: no Feeds tab without feeds.
func (a *App) pages() int {
	if a.feeds == nil {
		return 1
	}

	return numPages
}

func (a *App) onFeeds() bool { return a.page == pageFeeds && a.fv != nil }

func (a *App) showPage(p int) {
	if p == pageFeeds {
		a.openFeeds()
		return
	}

	a.page = pageTorrents
}

func (a *App) nextPage(dir int) {
	n := a.pages()
	a.showPage((a.page + n + dir) % n)
}

// pageKey switches tabs for the keys that do so on every page, and reports
// whether it took the key.
func (a *App) pageKey(ev *tcell.EventKey) bool {
	if ev.Key() != tcell.KeyRune {
		return false
	}

	r := ev.Rune()

	if ev.Modifiers()&tcell.ModAlt != 0 {
		if r >= '1' && int(r-'1') < a.pages() {
			a.showPage(int(r - '1'))
			return true
		}

		return false
	}

	switch r {
	case ']':
		a.nextPage(1)
	case '[':
		a.nextPage(-1)
	default:
		return false
	}

	return true
}

// pageChord is gt and gT, as in Vim; it reports whether it was one.
func (a *App) pageChord(first, second rune) bool {
	if first != 'g' {
		return false
	}

	switch second {
	case 't':
		a.nextPage(1)
	case 'T':
		a.nextPage(-1)
	default:
		return false
	}

	return true
}

// drawTabs draws the tab bar on row y, each tab with how many it holds.
func (a *App) drawTabs(cv canvas, y int) {
	cv.fillRow(0, y, stNormal)

	x := 1
	a.pageX[0] = x

	for p := range a.pages() {
		n := len(a.all)

		if p == pageFeeds {
			n = len(a.feeds.Feeds())
		}

		label := fmt.Sprintf(" %s %d ", pageNames[p], n)
		st := stDim

		if p == a.page {
			st = stSelected
		}

		x += cv.text(x, y, label, st) + 1
		a.pageX[p+1] = x
	}

	a.tabsY = y
}

// tabMouse switches to the tab clicked, and reports whether one was.
func (a *App) tabMouse(x, y int) bool {
	if y != a.tabsY {
		return false
	}

	for p := range a.pages() {
		if x >= a.pageX[p] && x < a.pageX[p+1]-1 {
			a.showPage(p)
			return true
		}
	}

	return false
}
