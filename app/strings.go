package app

import "fmt"

// Every string the interface shows lives here, so wording is changed in one
// place. Labels, titles and menu entries are in title case; messages are
// sentences.

const appName = "bt"

// Panes and tabs.
const (
	strTorrents       = "Torrents"
	strGeneral        = "General"
	strFiles          = "Files"
	strPeers          = "Peers"
	strTrackers       = "Trackers"
	strHelp           = "Help"
	strBrowse         = "Open Torrent"
	strNoTorrents     = "No Torrents"
	strNoMatches      = "No Matches"
	strNoFiles        = "Metadata Not Yet Received"
	strNoPeers        = "No Peers Connected"
	strNoTrackers     = "No Trackers"
	strNoneChosen     = "No Torrent Selected"
	strFeeds          = "Feeds"
	strItems          = "Items"
	strNoFeeds        = "No Feeds · a to Add One"
	strNoItems        = "No Items"
	strFetching       = "Fetching…"
	strRules          = "Rules"
	strNoRules        = "No Rules · a to Add One"
	strRulesHint      = "matches are added now and as they appear"
	strNoneChosenFeed = "No Feed Selected"
	strDefaultDir     = "Default"
)

// List columns.
const (
	colName     = "Name"
	colSize     = "Size"
	colDone     = "Done"
	colStatus   = "Status"
	colDown     = "Down"
	colUp       = "Up"
	colPeers    = "Peers"
	colETA      = "ETA"
	colAddr     = "Address"
	colClient   = "Client"
	colFlags    = "Flags"
	colTier     = "Tier"
	colURL      = "URL"
	colSeeds    = "Seeds"
	colLeech    = "Leechers"
	colNext     = "Next"
	colPath     = "Path"
	colCreated  = "Created"
	colModified = "Modified"
	colMode     = "Mode"
	colItems    = "Items"
	colRules    = "Rules"
	colInclude  = "Include"
	colExclude  = "Exclude"
	colSaveIn   = "Save In"
	colMatches  = "Matches"
	colUpdated  = "Updated"
	colTitle    = "Title"
	colPosted   = "Posted"
)

// General tab labels.
const (
	lblName     = "Name"
	lblStatus   = "Status"
	lblPieces   = "Pieces"
	lblSpeed    = "Speed"
	lblTransfer = "Transferred"
	lblPeers    = "Peers"
	lblETA      = "Remaining"
	lblSavedIn  = "Saved In"
	lblHash     = "Info Hash"
	lblAdded    = "Added"
	lblComment  = "Comment"
	lblError    = "Error"
	lblPrivate  = "Private"
)

// Values and phrases.
const (
	strOf          = "%s of %s"
	strPieceInfo   = "%d of %d · %s each"
	strPeerInfo    = "%d connected, %d seeding · %d known"
	strRatio       = "ratio %.2f"
	strYes         = "Yes"
	strUnknown     = "Unknown"
	strDone        = "Done"
	strNow         = "Now"
	strPaused      = "Paused"
	strDHTNodes    = "DHT %d"
	strDHTOff      = "DHT off"
	strPortInfo    = "Port %d"
	strNoPort      = "No incoming port"
	strFilterLabel = "Filter: %s"
	strConfirm     = "Confirm"
	strConfirmKeys = "y yes · any other key no"
	strAdded       = "Added"
	strMatches     = "Matches"
)

// Prompts and messages.
const (
	promptCommand     = "Command: "
	promptAdd         = "Add (file or magnet): "
	promptSearch      = "Filter: "
	promptRemove      = "Remove %s?"
	promptDelete      = "Remove %s and delete its files?"
	promptSaveIn      = "Save in: "
	promptMakeFrom    = "New torrent from: "
	promptTrackers    = "Trackers: "
	promptPrivate     = "Private?"
	promptSaveAs      = "Save as: "
	promptReplace     = "Replace %s?"
	msgAdded          = "Added %s"
	msgRemoved        = "Removed %s"
	msgDeleted        = "Removed %s and deleted its files"
	msgPaused         = "Paused %s"
	msgResumed        = "Resumed %s"
	msgRechecking     = "Checking %s"
	msgCopied         = "Copied the magnet link"
	msgCopiedHash     = "Copied the info hash"
	msgCopiedPath     = "Copied the path"
	msgFinished       = "%s: %s"
	msgWanted         = "%d files will download"
	msgSkipped        = "%d files skipped"
	msgTheme          = "Theme %s"
	msgHashing        = "Hashing %s: %d%%"
	msgMade           = "Made %s and seeding it"
	errMaking         = "A torrent is already being made"
	errTracker        = "%s is not a tracker URL"
	errNoTorrent      = "No torrent selected"
	errNotFilesTab    = "Files can be chosen in the Files tab"
	msgHiddenShown    = "Hidden files shown"
	msgHiddenHidden   = "Hidden files hidden"
	promptFeedURL     = "Feed URL: "
	promptFeedName    = "Name (empty for the feed's own title): "
	promptRuleInclude = "Include titles matching (regex): "
	promptRuleExclude = "Exclude titles matching (regex, empty for none): "
	promptRuleDir     = "Save in (empty for the default folder): "
	promptRuleDrop    = "Delete the rule %s?"
	promptFeedDrop    = "Stop following %s?"
	msgFeedAdded      = "Following %s"
	msgFeedRemoved    = "Stopped following %s"
	msgRuleSaved      = "Rule saved"
	msgRuleRemoved    = "Rule deleted; what it added stays"
	msgFeedRenamed    = "Renamed to %s"
	msgRefreshing     = "Fetching %s"
	msgRefreshAll     = "Fetching every feed"
	msgAddingItem     = "Adding %s"
	msgCopiedLink     = "Copied the link"
	errNoFeed         = "No feed selected"
	errNoItem         = "No item selected"
	errNoRule         = "No rule selected"
	errNoFeeds        = "Feeds are not available"
)

// Command palette entries.
const (
	cmdAdd        = "Add Torrent"
	cmdAddTo      = "Add Torrent to Folder"
	cmdBrowse     = "Open Torrent File"
	cmdMake       = "New Torrent"
	cmdPause      = "Pause or Resume"
	cmdRecheck    = "Check Files Again"
	cmdRemove     = "Remove Torrent"
	cmdDelete     = "Remove Torrent and Delete Files"
	cmdCopyMagnet = "Copy Magnet Link"
	cmdCopyHash   = "Copy Info Hash"
	cmdCopyPath   = "Copy Path"
	cmdFilter     = "Filter by Name"
	cmdNextTheme  = "Next Theme"
	cmdTheme      = "Theme: %s"
	cmdHelp       = "Help"
	cmdQuit       = "Quit"
	cmdFeeds      = "Feeds"
	cmdTorrents   = "Torrents"
	cmdAddFeed    = "Follow a Feed"
	cmdRefresh    = "Fetch Every Feed"
	cmdAddRule    = "Add Rule"
	cmdEditRule   = "Change Rule"
	cmdDropRule   = "Delete Rule"
	cmdAddItem    = "Add Feed Item"
	cmdCopyItem   = "Copy Item Link"
	cmdRenameFeed = "Rename Feed"
	cmdFetchFeed  = "Fetch This Feed"
	cmdDropFeed   = "Stop Following Feed"
)

// Help screen sections.
const (
	helpMoving   = "Moving"
	helpTorrents = "Torrents"
	helpFiles    = "Files"
	helpBrowsing = "Open Torrent"
	helpFeeds    = "Feeds"
	helpFinding  = "Finding"
	helpCommands = "Commands"
	helpLeaving  = "Leaving"
)

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

type helpKey struct{ keys, what string }

type helpSection struct {
	title string
	keys  []helpKey
}

var helpSections = []helpSection{
	{
		helpMoving,
		[]helpKey{
			{
				"j k  ↓ ↑",
				"Move",
			},
			{
				"gg G  Home End",
				"The first or last row",
			},
			{
				"PgDn PgUp",
				"Move a screen",
			},
			{
				"Ctrl-D Ctrl-U",
				"Move half a screen",
			},
			{
				"Tab  Enter  Esc",
				"Move between the list and the detail pane",
			},
			{
				"h l  ← →  1 2 3 4",
				"General, Files, Peers or Trackers tab",
			},
			{
				"[ ]  gt gT",
				"The tab before or after: Torrents, Feeds",
			},
			{
				"Alt-1 Alt-2",
				"The Torrents or Feeds tab",
			},
			{
				"Mouse",
				"Click to choose, wheel to scroll",
			},
		},
	},
	{
		helpTorrents,
		[]helpKey{
			{
				"a",
				"Add a .torrent file or a magnet link",
			},
			{
				"A",
				"Add, choosing the folder to save in",
			},
			{
				"o",
				"Browse for a .torrent file and add it",
			},
			{
				"Ctrl-O",
				"In the add prompt: browse for the file",
			},
			{
				"n",
				"Make a torrent from a file or folder",
			},
			{
				"Paste",
				"Pasting a magnet link adds it",
			},
			{
				"Space  p",
				"Pause or resume",
			},
			{
				"r",
				"Check the files on disk again",
			},
			{
				"dd  Delete",
				"Remove the torrent, keeping its files",
			},
			{
				"Shift-Delete  D",
				"Remove the torrent and delete its files",
			},
			{
				"yy  c",
				"Copy the magnet link",
			},
			{
				"f",
				"The Feeds tab: follow RSS and Atom feeds of torrents",
			},
		},
	},
	{
		helpFiles,
		[]helpKey{
			{
				"Space",
				"Download the file or skip it",
			},
			{
				"+  -",
				"Download every file, or skip every file",
			},
		},
	},
	{
		helpBrowsing,
		[]helpKey{
			{
				"Enter  l  →",
				"Open the folder, or add the .torrent file",
			},
			{
				"-  h  ←  Backspace",
				"The folder above",
			},
			{
				"I",
				"Show or hide hidden files",
			},
			{
				"Esc  q",
				"Close the browser",
			},
		},
	},
	{
		helpFeeds,
		[]helpKey{
			{
				"Tab  Shift-Tab  Esc",
				"Move between the feeds, the rules and the items",
			},
			{
				"a  Paste",
				"In the feeds: follow a feed",
			},
			{
				"a",
				"In the rules or items: add a rule",
			},
			{
				"e  Enter",
				"In the rules: change the rule",
			},
			{
				"Enter  Space",
				"In the items: add the item",
			},
			{
				"dd  Delete",
				"Stop following the feed, or delete the rule",
			},
			{
				"n",
				"Rename the feed",
			},
			{
				"r  R",
				"Fetch this feed, or every feed, now",
			},
			{
				"yy  c",
				"Copy the item's link",
			},
		},
	},
	{
		helpFinding,
		[]helpKey{
			{
				"/  Ctrl-F",
				"Filter the list by name; Esc clears it",
			},
		},
	},
	{
		helpCommands,
		[]helpKey{
			{
				":  Ctrl-P",
				"Every command, found by typing part of its name",
			},
			{
				"t",
				"Next colour theme",
			},
		},
	},
	{
		helpLeaving,
		[]helpKey{
			{
				"?  F1",
				"This help",
			},
			{
				"q  Ctrl-Q  Ctrl-C",
				"Quit; torrents carry on next time",
			},
		},
	},
}
