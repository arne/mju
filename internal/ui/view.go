package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ink paints one row; raised rows sit on the surface tier.
type ink struct {
	base lipgloss.Style
	m    *Model
}

func (m *Model) ink(raised bool) ink {
	s := lipgloss.NewStyle()
	if raised {
		s = s.Background(m.th.Surface)
	}
	return ink{base: s, m: m}
}

func (k ink) fg(s string) string     { return k.base.Foreground(k.m.th.Fg).Render(s) }
func (k ink) head(s string) string   { return k.base.Foreground(k.m.th.Fg).Bold(true).Render(s) }
func (k ink) label(s string) string  { return k.base.Foreground(k.m.th.Label).Render(s) }
func (k ink) dim(s string) string    { return k.base.Foreground(k.m.th.Dim).Render(s) }
func (k ink) rule(s string) string   { return k.base.Foreground(k.m.th.Rule).Render(s) }
func (k ink) accent(s string) string { return k.base.Foreground(k.m.th.Accent).Render(s) }
func (k ink) warn(s string) string   { return k.base.Foreground(k.m.th.Warning).Render(s) }
func (k ink) bad(s string) string    { return k.base.Foreground(k.m.th.Negative).Render(s) }
func (k ink) pad(n int) string       { return k.base.Render(strings.Repeat(" ", max(n, 0))) }

// fill pads s with the row's ground to exactly w cells.
func (k ink) fill(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := lipgloss.Width(s)
	if n > w {
		return ansi.Truncate(s, w, "…")
	}
	return s + k.pad(w-n)
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.ReportFocus = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "mju"
	if song, ok := m.nowPlaying(); ok {
		v.WindowTitle = plainText("♪ " + song.Title + " · " + m.play.Album.ArtistName(song))
	}
	return v
}

func (m Model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	k := m.ink(false)
	lw := m.leftWidth()
	rw := max(m.width-lw-1, 0)

	var rows []string
	if m.headerHeight() > 0 {
		info, progress := m.strip()
		rule := strings.Repeat("─", m.width)
		if !m.search.open {
			rule = strings.Repeat("─", lw) + "┬" + strings.Repeat("─", rw)
		}
		rows = append(rows, k.fill(progress, m.width), k.fill(info, m.width), k.rule(rule))
	}

	if m.search.open {
		return strings.Join(append(rows, m.renderSearch()...), "\n")
	}

	sep := k.rule("│")
	for i := range m.bodyHeight() {
		rows = append(rows, m.artistLine(m.artistTop+i, lw)+sep+m.albumLine(m.rightTop+i, rw))
	}
	return strings.Join(rows, "\n")
}

// strip renders the two-line player: progress, then track info.
func (m Model) strip() (string, string) {
	k := m.ink(false)
	song, ok := m.nowPlaying()
	var dur float64
	if ok {
		dur = m.play.State.Duration
		if dur <= 0 {
			dur = float64(song.Duration)
		}
	}

	pos := clock(m.play.State.Position)
	total := clock(dur)
	var times string
	if ok {
		times = " " + k.fg(pos) + k.dim(" / ") + k.label(total) + " "
	} else {
		times = k.dim(" " + pos + " / " + total + " ")
	}
	barW := max(m.width-lipgloss.Width(times)-1, 1)
	filled := 0
	if ok && dur > 0 {
		filled = clamp(int(m.play.State.Position/dur*float64(barW)), 0, barW)
	}
	progress := " " + k.label(strings.Repeat("━", filled)) + k.rule(strings.Repeat("─", barW-filled)) + times

	switch {
	case m.err != "":
		return " " + k.bad("! "+m.err), progress
	}
	icon := "⏵"
	if m.play.State.Paused {
		icon = "॥"
	}
	dot := k.dim(" · ")
	info := " " + k.accent(icon) + " " + k.head(song.Title) + dot + k.label(m.play.Album.ArtistName(song)) + dot + k.label(m.play.Album.Name)
	return info, progress
}

func (m Model) leftWidth() int {
	w := 12
	for _, a := range m.artists {
		w = max(w, lipgloss.Width(a.Name)+2)
	}
	return min(w, 32, max(m.width/3, 12))
}

// artistLine: names in label at rest, the open artist in fg,
// the cursor in accent on the surface, one cell of margin each side.
func (m Model) artistLine(i, w int) string {
	if m.scanning && i == m.artistTop+m.bodyHeight()-1 {
		k := m.ink(false)
		return k.fill(k.pad(1)+k.warn("scanning…"), w)
	}
	if i >= len(m.artists) {
		return m.ink(false).pad(w)
	}
	cursor := i == m.artistCur && m.focus == paneArtists
	k := m.ink(cursor)
	name := ansi.Truncate(m.artists[i].Name, w-2, "…")
	var s string
	switch {
	case cursor:
		s = k.pad(1) + k.accent(name)
	case i == m.artistCur:
		s = k.pad(1) + k.fg(name)
	default:
		s = k.pad(1) + k.label(name)
	}
	return k.fill(s, w)
}

func (m Model) albumLine(i, w int) string {
	rest := m.ink(false)
	albums := m.currentAlbums()
	if len(albums) == 0 || i >= len(m.lines) || m.lines[i].album < 0 {
		if i == 0 && len(albums) == 0 {
			if a, ok := m.currentArtist(); ok && m.loading[a.ID] {
				return rest.fill(rest.dim("   loading…"), w)
			}
		}
		return rest.pad(w)
	}
	l := m.lines[i]
	coverCell := strings.Repeat(" ", coverCols)
	if l.cover != "" {
		coverCell = l.cover
	}
	prefix := " " + coverCell + " "
	tw := w - lipgloss.Width(prefix)
	if tw <= 0 || l.kind == lineBlank {
		return rest.fill(prefix, w)
	}

	cursor := m.focus == paneAlbums && len(m.selectable) > 0 && m.selectable[m.rowCur] == i
	k := m.ink(cursor)
	gutter := k.pad(2)
	if cursor {
		gutter = k.accent("› ")
	}

	album := albums[l.album]
	var text string
	switch l.kind {
	case lineHeader:
		title := k.head(album.Name)
		if cursor {
			title = k.accent(album.Name)
		}
		text = gutter + title
		if album.Year > 0 {
			text += k.label(fmt.Sprintf("  %d", album.Year))
		}
	case lineTrack:
		s := album.Songs[l.track]
		num := k.label(fmt.Sprintf("%3d", s.Track))
		if cur, ok := m.nowPlaying(); ok && cur.ID == s.ID {
			num = k.accent("  ♪")
		}
		d := clock(float64(s.Duration))
		room := tw - 2 - 3 - 2 - lipgloss.Width(d) - 2
		t := ansi.Truncate(s.Title, max(room, 1), "…")
		title := k.fg(t)
		if cursor {
			title = k.accent(t)
		}
		used := lipgloss.Width(t)
		if a := album.TrackArtist(s); a != "" && room-used > 6 {
			a = ansi.Truncate(a, room-used-3, "…")
			title += k.dim(" · ") + k.label(a)
			used += 3 + lipgloss.Width(a)
		}
		gap := max(tw-2-3-2-used-lipgloss.Width(d)-1, 1)
		text = gutter + num + k.pad(2) + title + k.pad(gap) + k.label(d) + k.pad(1)
	}
	return prefix + k.fill(text, tw)
}

func clock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	t := int(sec)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
