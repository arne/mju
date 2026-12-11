# mju

A keyboard-driven TUI music player for Subsonic servers (built against
[gonic](https://github.com/sentriz/gonic)). Album artists on the left, their albums in
chronological order on the right with truecolor half-block covers, and media keys over MPRIS.

## Install

```sh
nix profile install github:arne/mju
```

or as a flake input, using `packages.<system>.default`. The package wraps mpv, and ships a
fjordxy app entry so the launcher lists it as a terminal app.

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

See [DESIGN.md](DESIGN.md) for the reasoning.
