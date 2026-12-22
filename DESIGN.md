# mju — design

A keyboard-driven TUI music player that streams from a Subsonic server (gonic on roar).

## v1

### Layout

```
 ⏵ Let It Happen · Tame Impala · Currents
  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━────────────────────────────────── 3:12 / 7:47
 Arcade Fire     │ ▀▀▀▀▀▀▀▀  Currents  2015
 Elliott Smith   │ ▀▀▀▀▀▀▀▀    1  Let It Happen                         7:47
▸Tame Impala     │ ▀▀▀▀▀▀▀▀    2  Nangs                                 1:47
 Taylor Swift    │ ▀▀▀▀▀▀▀▀    3  The Moment                            4:15
```

- **Player**: shown only while something plays — a full-width progress bar with elapsed / total,
  then `title · artist · album`, then a rule that joins the pane divider. The window title and the
  terminal's program status (OSC 7501) follow the playing track. Rules and dividers are a dim grey, below the text.
- **Left pane**: album artists only (no guest/track artists). An artist's page lists only albums
  they are an album artist on — gonic's `getArtist` also returns albums they merely feature on.
  Various-artists soundtracks (`isCompilation` plus a `Soundtrack` release type) are gathered
  under a synthetic "Soundtracks" artist, sorted in with the rest; Various Artists drops out once
  it has nothing else. Scores credited to one composer or band stay with them.
- **Right pane**: the selected artist's albums, chronological by the release's own year,
  tracks expanded under each album, with a small truecolor half-block (`▀`) cover beside each album.
  A track's artist follows its title (`City Girl · Kevin Shields`) when it differs from the
  album artist; gonic's `[no artist]` is left blank and falls back to the album artist when playing.

### Colour

Follows fjordxy's STYLE.me.md: colour is rare, typography carries hierarchy. Tokens are read
from `~/.local/state/fjordxy/current/shell.json` (the active preset), falling back to bases.

| token     | use in mju                                                        |
|-----------|-------------------------------------------------------------------|
| `fg`      | track titles, album titles (bold), the open artist, elapsed time  |
| `label`   | other artists, track numbers, durations, years, player meta, filled progress |
| `dim`     | middots, loading                                                  |
| `rule`    | dividers, empty progress, cover placeholders                      |
| `surface` | the row under the cursor                                          |
| `accent`  | the cursor (`›` and its row's text), the playing track's `♪`, the player's `⏵`/`॥` |
| `negative`| errors                                                            |

### Behaviour

- Enter on a track plays the album from that track onwards; Enter on an album header plays it
  from the start. No separate queue; playback stops at the end of the album.
- Quitting doesn't stop the music, and there is one way to quit: closing the window and `q` both
  close the UI. If something is loaded, mju saves where it is and starts `mju background` in a
  systemd user unit of its own (`systemd-run`, else a detached process), which plays on from
  `resume.json` with mpv and MPRIS but no UI. Opening mju takes over from it as from any other mju.
  It ends when playback has been stopped for 3 s, or on SIGTERM. The handoff
  restarts mpv, so the music drops out for about a second.

### Keys

| Key            | Action                          |
|----------------|---------------------------------|
| `j` / `k`      | down / up                       |
| `h` / `l`      | switch pane                     |
| Tab / Shift+Tab| next / previous album; past the last (or first) album, back to the artists |
| `g` / `G`      | top / bottom                    |
| Enter          | play from here                  |
| Space          | play / pause                    |
| `n` / `p`      | next / previous track           |
| `←` / `→`      | seek −/+ 5 s                    |
| Ctrl+S         | go to artist / album            |
| `r`            | ask gonic to rescan, then reload the library |
| `q`            | quit                            |

### Mouse

Click an artist to open it; click a track or album header to put the cursor there (the cover
selects its album); double-click to play from there. The wheel moves through the pane under the
pointer. Clicking the progress bar seeks; clicking a search result goes to it. Mouse reporting
takes over plain drag-selection in the terminal — Shift+drag still selects text in Ghostty.

### Keeping up with the library

The library reloads when the window gains focus (at most every 30 s), so tracks added while mju
sat off screen are there when you come back. `r` asks gonic to rescan first, for when its file
watcher missed something; `scanning…` shows in `warning` at the foot of the artist list meanwhile.
Reloads keep the open artist and cursor in place.

### Core and model

Playback lives in `internal/core`: the queue, mpv, and a model of what is playing (`rev`,
`state`, `album`, `track`, `elapsed`, `error`). Everything else is a shell of it. The TUI, MPRIS
and the CLI read the model and send actions (`play`, `pause`, `toggle`, `next`, `prev`, `stop`,
`seek`), and none of them changes the model. `Act(verb, args)` with JSON args is the one way in
from outside the process, so a new shell, such as a Rex block, needs nothing the CLI doesn't use.

The cursor, scroll and search are the TUI's own view state, not part of the model. Neither is the
library, which is large and changed only by gonic. The model carries the cover's id, not its URL:
a gonic URL holds the server token, so only MPRIS, which needs one, builds it.

### One instance, remote control

A flock on `$XDG_RUNTIME_DIR/mju.lock` keeps it to one mju per user. A second launch takes over:
it reads the album id, track and position from the model's `Get` (or, from a mju that predates
the model, `mju:albumId` in the MPRIS metadata), calls MPRIS `Quit` on the old one, waits for the
lock and resumes there — so a mju orphaned by a lost window comes back by launching it again. SIGHUP/SIGTERM quit cleanly, and mpv gets a parent-death signal
as a backstop, so a closed terminal never leaves audio playing. `mju <command>` (play, pause,
toggle, next, prev, stop, seek ±s, status, watch, act) finds the running instance on the session
bus by its MPRIS name and drives it through `no.azf.mju.Core` on the same connection — no second
IPC channel. Raising the window on a second launch is
the launcher's job: the shipped `mju.desktop` lets springchick attribute the terminal window to
`mju` and raise it.

### Resuming after a restart

mju writes album id, track, position and pause to `$XDG_STATE_HOME/mju/resume.json` whenever it
quits, and `mju resume` starts from that file. Under a terminal that sets `OSC7577_TOKEN`, mju
reports `mju resume` once at startup (Program Resume Protocol) and unsets the token so mpv never
sees it. The command stays fixed and the state lives in the file rather than in `argv`: one mju
runs per user anyway, the report never goes stale, and Rex's trust rule is a single literal
command. Quitting with `q`, or being taken over, sends `clear`; SIGHUP/SIGTERM don't, since
that's the terminal or the machine going away, which is when resuming should happen.

The package sets mpv's path at link time (`player.MPV`) instead of wrapping `mju` in a script, so
the running process is `mju` itself — Rex checks that the reporting process is the program the
command starts.

### Go-to (Ctrl+S)

Replaces the panes with a prompt and a list of artists and albums. Matching ignores case and
accents (`bjork` → Björk); each word must match the name, or for albums the artist
(`taylor folk` → folklore) or, on compilations, a track artist (`kevin shields` → Lost in
Translation). ↑/↓ or Ctrl+N/P move, Enter opens the artist with the cursor on the
album, Esc closes. The album list is refetched each time it opens, so new additions show up.

### Integration

- Server: Subsonic API with salted-token auth. Gonic's `search3` only matches song titles,
  so browsing goes through `getArtists` → `getArtist` → `getAlbum`.
- Playback: mpv (`--idle`, JSON IPC socket). The album's tracks are loaded as an mpv playlist.
- Media keys: MPRIS (`org.mpris.MediaPlayer2.mju`) on the session bus.
- Config: `~/.config/mju/config.toml` with `server`, `username`, `password`.

## v2 candidates

- Playlists: left pane toggles between Artists and Playlists.
- Sort by original release date (e.g. Taylor's Version re-recordings).
