# mju

A keyboard-driven TUI music player for Subsonic servers (built against
[gonic](https://github.com/sentriz/gonic)). Album artists on the left, their albums in
chronological order on the right with truecolor half-block covers, and media keys over MPRIS.
Various-artists soundtracks get their own "Soundtracks" entry, with each track's artist shown.

## Install

```sh
nix profile install git+https://knot.azf.no/azf.no/mju
```

or as a flake input, using `packages.<system>.default`. The package points mju at its own mpv,
and ships a desktop entry and a fjordxy app entry.

## Configure

`~/.config/mju/config.toml`:

```toml
server = "http://roar:4747"
username = "admin"
password = "…"
```

Colours come from the active fjordxy palette (`~/.local/state/fjordxy/current/shell.json`),
falling back to bases. Extra mpv options go in `MJU_MPV_FLAGS`, e.g.
`MJU_MPV_FLAGS="--audio-device=pipewire/…"`.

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

A running mju can be driven from the command line. Media keys and `playerctl` work too, over MPRIS.

```sh
mju status            # playing  Let It Happen · Tame Impala · Currents  3:12 / 7:47
mju toggle            # also: pause, next, prev, stop
mju play al-162 2     # play an album from its third track; plain `mju play` resumes
mju seek -10          # relative, in seconds
```

Scripts can read and drive the same model the player draws from:

```sh
mju status --json     # {"rev":8,"state":"paused","album":{…},"track":{…},"elapsed":31.5}
mju watch             # the model as JSON lines, now and after every change
mju act seek '{"to":30}'   # any action with JSON args; `mju act` lists them
```

On the session bus this is `no.azf.mju.Core` at `/no/azf/mju`: `Get`, `Act(verb, args)`, `Verbs`
and a `Changed` signal.

Quitting doesn't stop the music. When the window closes or you press `q`, mju hands playback to
a copy of itself in the background, which media keys and `mju` commands still reach; opening mju
again takes it back. Stop the music with the stop key or `mju stop`.

Only one mju runs at a time. Starting another takes over: the running one quits and the new one
carries on with the same album, track and position, so a mju whose window went missing is
recovered by simply launching it again. The package ships a `mju.desktop` (`Terminal=true`), so
launchers that raise an app's existing window — springchick does — bring the running mju forward
instead.

## Resuming

mju saves where playback was when it quits (`~/.local/state/mju/resume.json`), and `mju resume`
starts from there.

Terminals that support the
[Program Resume Protocol](https://www.superlogical.com/rex/docs/build/program-resume) (OSC 7577)
are told to run `mju resume` if they restart, so after a reboot or a Rex server restart mju comes
back in its pane, playing where it was. Quitting with `q` takes that back. Rex resumes only
programs it trusts, so add this to `~/.config/rex/init.lua`:

```lua
rex.set("resume.trust.mju", { command = { "mju", "resume" } })
```

See [DESIGN.md](DESIGN.md) for the reasoning.
