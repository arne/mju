# mju

A keyboard-driven TUI music player for Subsonic servers (built against
[gonic](https://github.com/sentriz/gonic)). Album artists on the left, their albums in
chronological order on the right with truecolor half-block covers, and media keys over MPRIS.
Various-artists soundtracks get their own "Soundtracks" entry, with each track's artist shown.

## Install

```sh
nix profile install github:arne/mju
```

or as a flake input, using `packages.<system>.default`. The package wraps mpv, and ships a
desktop entry and a fjordxy app entry.

## Configure

`~/.config/mju/config.toml`:

```toml
server = "http://roar:4747"
username = "admin"
password = "…"
```

Colours come from the active fjordxy palette (`~/.local/state/fjordxy/current/shell.json`),
falling back to bases.

## Keys

| Key | Action |
|---|---|
| `j` / `k`, `g` / `G` | move, top / bottom |
| `h` / `l` | switch pane |
| Tab / Shift+Tab | next / previous album, then back to the artists |
| Enter | play from here |
| Space, `n` / `p`, `←` / `→` | pause, next / previous, seek 5 s |
| Ctrl+S | go to artist / album |
| `r` | rescan the library |
| `q` | quit |

The mouse works too: click to select, double-click to play, click the progress bar to seek.

## Remote control

A running mju can be driven from the command line (over its MPRIS interface, so media keys
and `playerctl` work the same way):

```sh
mju status            # playing  Let It Happen · Tame Impala · Currents  3:12 / 7:47
mju toggle            # also: play, pause, next, prev, stop
mju seek -10          # relative, in seconds
```

Only one mju runs at a time. Starting another takes over: the running one quits and the new one
carries on with the same album, track and position, so a mju whose window went missing is
recovered by simply launching it again. The package ships a `mju.desktop` (`Terminal=true`), so
launchers that raise an app's existing window — springchick does — bring the running mju forward
instead.

Extra mpv options go in `MJU_MPV_FLAGS`, e.g. `MJU_MPV_FLAGS="--audio-device=pipewire/…"`.

See [DESIGN.md](DESIGN.md) for the reasoning.
