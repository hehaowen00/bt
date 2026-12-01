# bt

A BitTorrent client for the terminal, written in Go. It speaks the protocol
itself (trackers, the DHT, the peer wire protocol, magnet metadata), so it is
one binary with no daemon behind it.

## Features

- `.torrent` files, magnet links and bare info hashes.
- Peers from HTTP and UDP trackers, the DHT (no trackers needed) and peer
  exchange.
- Metadata for a magnet link is fetched from peers.
- Rarest-first piece picking, request pipelining sized to each peer's
  speed, and an endgame so the last piece does not wait on the slowest peer.
- Uploads to other peers, with the usual choking: the four best, plus one
  at random.
- Choose which files of a torrent to download.
- Make a torrent from a file or folder, with your own trackers, and seed it
  straight away.
- Files already on disk are checked rather than downloaded again; `r`
  checks them on request.
- Torrents, their progress and file choices carry over between runs.
- Only verified pieces are written, each once; progress is saved at most
  every 30 seconds.
- RSS and Atom feeds of torrents: browse their items and add them, or give
  a feed rules that add what they match, now and as new items appear.
- Seven colour themes, mouse support, and a command palette.

## Installation

You need Go.

```bash
make build                               # builds ./bt
make install                             # into ~/.local/bin
sudo make install PREFIX=/usr/local      # or system-wide
```

`make help` lists every target.

## Use

```bash
bt                                    # open the list
bt file.torrent 'magnet:?xt=urn:btih:…'  # and add these
```

Press `n` to make a torrent: it asks for the file or folder, the
trackers (URLs separated by spaces, or none to rely on the DHT), whether
it is private when there are trackers, and where to save the `.torrent`.
The files are hashed in the background, and the new torrent seeds from
where they are.

Press `a` to add a torrent. The prompt completes paths with Tab, and
Ctrl-O opens a file browser at the folder typed so far. Pasting a magnet
link anywhere opens the prompt with the link in it.

Press `o` to go straight to the browser. It lists folders and `.torrent`
files, folders first, with their size, creation and modification times and
permissions. Enter (or `l`, →) opens a folder or adds the file, `-` (or
`h`, ←, Backspace) goes up, `I` shows hidden files, and Esc or `q` closes it.

Tabs along the top row switch between the torrents and the feeds; each
shows how many it holds. `[` and `]` (or `gt` and `gT`) go to the tab
before or after, Alt-1 and Alt-2 go straight to one, and a click on a tab
opens it.

The Torrents tab has the torrent list at the top and a detail pane below
it, with four tabs: General, Files, Peers and Trackers. Questions open in a box
over the screen, and messages and errors appear in the bottom right corner
for a few seconds.

| key                    | action                                     |
| ---------------------- | ------------------------------------------ |
| `j` `k` ↓ ↑            | move                                       |
| `gg` `G` Home End      | first, last row                            |
| PgDn PgUp              | a screen down, up                          |
| Ctrl-D Ctrl-U          | half a screen down, up                     |
| Tab Enter Esc          | move between the list and the detail pane  |
| `h` `l` ← → `1`–`4`    | General, Files, Peers, Trackers tab        |
| `[` `]` `gt` `gT`      | the Torrents or Feeds tab                  |
| Alt-1 Alt-2            | the Torrents tab, the Feeds tab            |
| `a`                    | add a .torrent file or magnet link         |
| `A`                    | add, choosing the folder to save in        |
| `o`                    | browse for a .torrent file and add it      |
| Ctrl-O                 | in the add prompt: browse for the file     |
| `n`                    | make a torrent from a file or folder       |
| `f`                    | the Feeds tab                              |
| Space `p`              | pause or resume                            |
| Space                  | in the Files tab: download or skip the file |
| `+` `-`                | in the Files tab: download or skip every file |
| `r`                    | check the files on disk again              |
| `dd` Delete            | remove the torrent, keeping its files      |
| Shift-Delete `D`       | remove the torrent and delete its files    |
| `yy` `c`               | copy the magnet link                       |
| `/` Ctrl-F             | filter the list by name                    |
| `:` Ctrl-P             | command palette: every command, by name    |
| `t`                    | next theme                                 |
| `?` F1                 | every key                                  |
| `q` Ctrl-Q Ctrl-C      | quit; torrents resume next time; Ctrl-Q works from any screen |

Press `f` for the Feeds tab. It has three panes: the feeds you follow, the
rules of the one selected, and its items, with their title, size, when they
were posted, and whether a rule matches them or they were added already.
Feeds are fetched when bt starts and every 30 minutes after.

| key (in feeds)         | action                                     |
| ---------------------- | ------------------------------------------ |
| Tab Shift-Tab Esc      | move between the feeds, rules and items    |
| `a`, or paste a URL    | in the feeds: follow a feed                |
| `a`                    | in the rules or items: add a rule          |
| `e` Enter              | in the rules: change the rule              |
| Enter Space            | in the items: add the item                 |
| `dd` Delete            | stop following the feed, or delete the rule |
| `n`                    | rename the feed                            |
| `r` `R`                | fetch this feed, or every feed, now        |
| `yy` `c`               | copy the item's link                       |

A rule has an include pattern, an optional exclude pattern and an optional
folder to save in. Both patterns are regular expressions matched against
item titles, ignoring case: include `show name.*1080p` with exclude `hevc`
adds each 1080p episode that is not HEVC, and `.` includes everything. An
item is added when any rule includes it and that rule does not exclude it;
the first such rule says where it is saved.

A rule acts at once: when it is made or changed, the items in the feed now
that it matches are added, and after that every new item it matches is
added as it appears. An item is added only once, even if it leaves the feed
and comes back, and deleting a rule leaves what it added. A feed with no
rules adds nothing by itself.

Feeds, rules and what was seen are kept in `feeds.json` in the state
folder; a `filter` from an older bt becomes the feed's first rule. An
item's `.torrent` file is preferred to its magnet link, since it needs no
wait for metadata; trackers' `torrent:magnetURI` and `nyaa:infoHash` tags
are understood too.

The palette also copies the info hash or the path and picks a theme by
name. Copying goes through the terminal (OSC 52), so it works over SSH.

Peer flags in the Peers tab: `D` downloading from it, `d` it would send but
nothing is wanted from it, `U` uploading to it, `u` it wants to download but
is choked, `O` optimistic unchoke, `S` snubbed, `I` it connected to us.

## Configuration

`~/.config/bt/config` (or `$XDG_CONFIG_HOME/bt/config`), every line
optional:

```
download_dir = ~/Downloads
port = 6881          # for incoming peers; if taken, any free port is used
dht = yes            # find peers without trackers
seed_ratio = 0       # stop seeding at this upload ratio; 0 never stops
theme = terminal     # terminal, dark, light, solarized-dark, solarized-light, gruvbox, nord
```

State is kept in `~/.local/state/bt` (or `$XDG_STATE_HOME/bt`):
the torrent list, each `.torrent`, and which pieces are done.

## Layout

| package    | what                                                 |
| ---------- | ---------------------------------------------------- |
| `bencode`  | the encoding                                         |
| `metainfo` | .torrent files and magnet links, and making torrents |
| `tracker`  | HTTP and UDP announces                               |
| `dht`      | a read-only DHT node that finds peers                |
| `peer`     | the wire protocol's messages                         |
| `torrent`  | the engine: sessions, peers, picking, storage, state |
| `app`      | the terminal interface                               |

RESEARCH.md explains the choices; PENDING.md lists what is not done.
