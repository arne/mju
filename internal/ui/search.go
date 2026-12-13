package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/arne/mju/internal/subsonic"
)

type allAlbumsMsg struct {
	albums []subsonic.Album
	err    error
}

func loadAllAlbums(c *subsonic.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a, err := fetchAllAlbums(ctx, c)
		return allAlbumsMsg{a, err}
	}
}

type hit struct {
	artist int // index into m.artists, or -1 for an album
	album  subsonic.Album
	name   string
	score  int
}

type search struct {
	open  bool
	query string
	hits  []hit
	cur   int
	top   int
}

var foldT = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

func fold(s string) string {
	out, _, err := transform.String(foldT, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

// score ranks how well every word of q matches name, or failing that one
// of the contexts (an album's artists); 0 means no match.
func score(name string, contexts []string, q string) int {
	words := strings.Fields(q)
	if len(words) == 0 {
		return 1
	}
	n := fold(name)
	cs := make([]string, len(contexts))
	for i, c := range contexts {
		cs[i] = fold(c)
	}
	total := 0
	for _, w := range words {
		s := scoreWord(n, w)
		for _, c := range cs {
			if s > 0 {
				break
			}
			s = scoreWord(c, w) / 4
		}
		if s == 0 {
			return 0
		}
		total += s
	}
	return total
}

func scoreWord(n, q string) int {
	if n == "" {
		return 0
	}
	if i := strings.Index(n, q); i >= 0 {
		s := 1000 - i
		if i == 0 {
			s += 500
		} else if !unicode.IsLetter(rune(n[i-1])) && !unicode.IsDigit(rune(n[i-1])) {
			s += 300
		}
		return s
	}
	// subsequence match, penalised by gaps
	gaps, j := 0, 0
	nr, qr := []rune(n), []rune(q)
	for i := 0; i < len(nr) && j < len(qr); i++ {
		if nr[i] == qr[j] {
			j++
		} else if j > 0 {
			gaps++
		}
	}
	if j < len(qr) || gaps > 2*len(qr) {
		return 0
	}
	return max(500-gaps*10, 1)
}

func (m *Model) refreshSearch() {
	q := fold(strings.TrimSpace(m.search.query))
	var hits []hit
	for i, a := range m.artists {
		if s := score(a.Name, nil, q); s > 0 {
			hits = append(hits, hit{artist: i, name: a.Name, score: s + 50})
		}
	}
	for _, a := range m.allAlbums {
		if s := score(a.Name, albumArtists(a), q); s > 0 {
			hits = append(hits, hit{artist: -1, album: a, name: a.Name, score: s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return sortKey(hits[i].name) < sortKey(hits[j].name)
	})
	m.search.hits = hits
	m.search.cur, m.search.top = 0, 0
}

func albumArtists(a subsonic.Album) []string {
	out := []string{a.Artist}
	seen := map[string]bool{a.Artist: true}
	for _, s := range a.Songs {
		if n := a.TrackArtist(s); n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func (m *Model) openSearch() {
	m.search = search{open: true}
	m.refreshSearch()
}

func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	s := &m.search
	switch msg.String() {
	case "esc", "ctrl+s", "ctrl+c":
		s.open = false
		return nil
	case "enter":
		if len(s.hits) > 0 {
			h := s.hits[s.cur]
			s.open = false
			return m.goTo(h)
		}
		return nil
	case "down", "ctrl+n", "ctrl+j":
		s.cur = clamp(s.cur+1, 0, len(s.hits)-1)
	case "up", "ctrl+p", "ctrl+k":
		s.cur = clamp(s.cur-1, 0, len(s.hits)-1)
	case "backspace":
		if r := []rune(s.query); len(r) > 0 {
			s.query = string(r[:len(r)-1])
			m.refreshSearch()
		}
		return nil
	case "ctrl+u":
		s.query = ""
		m.refreshSearch()
		return nil
	default:
		k := msg.Key()
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			s.query += k.Text
			m.refreshSearch()
		}
		return nil
	}
	h := m.searchListHeight()
	if s.cur < s.top {
		s.top = s.cur
	} else if s.cur >= s.top+h {
		s.top = s.cur - h + 1
	}
	return nil
}

// goTo opens the hit's artist and, for an album, puts the cursor on it.
func (m *Model) goTo(h hit) tea.Cmd {
	idx := h.artist
	if idx < 0 {
		want := h.album.ArtistID
		if h.album.IsSoundtrack() {
			want = soundtracksID
		}
		for i, a := range m.artists {
			if a.ID == want {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil
		}
		m.pendingAlbum = h.album.ID
	}
	m.focus = paneAlbums
	m.artistCur = -1
	cmd := m.selectArtist(idx)
	m.applyPendingAlbum()
	return cmd
}

func (m *Model) applyPendingAlbum() {
	if m.pendingAlbum == "" {
		return
	}
	for ai, a := range m.currentAlbums() {
		if a.ID != m.pendingAlbum {
			continue
		}
		for si, li := range m.selectable {
			if l := m.lines[li]; l.kind == lineHeader && l.album == ai {
				m.rowCur = si
				m.rightTop = m.scrollTo(li)
				m.pendingAlbum = ""
				m.clampScroll()
				return
			}
		}
	}
}

func (m *Model) searchListHeight() int { return max(m.bodyHeight()-2, 1) }

func (m Model) renderSearch() []string {
	k := m.ink(false)
	w := m.width
	prompt := "   " + k.fg(m.search.query) + k.accent("▏")
	if m.search.query == "" {
		prompt = "   " + k.accent("▏") + k.dim("artist or album")
	}
	rows := []string{k.fill(prompt, w), k.rule(strings.Repeat("─", w))}

	nameW := 12
	for _, h := range m.search.hits {
		nameW = max(nameW, lipgloss.Width(h.name))
	}
	nameW = min(nameW, max(w/2, 12))

	h := m.searchListHeight()
	if len(m.search.hits) == 0 {
		rows = append(rows, k.fill("   "+k.dim("—"), w))
	}
	for i := m.search.top; i < len(m.search.hits) && i < m.search.top+h; i++ {
		hit := m.search.hits[i]
		cur := i == m.search.cur
		r := m.ink(cur)
		gutter := r.pad(2)
		name := ansi.Truncate(hit.name, nameW, "…")
		nameS := r.fg(name)
		if cur {
			gutter = r.accent("› ")
			nameS = r.accent(name)
		}
		meta := "artist"
		if hit.artist < 0 {
			meta = hit.album.Artist
			if hit.album.Year > 0 {
				meta += fmt.Sprintf(" · %d", hit.album.Year)
			}
		}
		line := gutter + nameS + r.pad(nameW-lipgloss.Width(name)+3) + r.label(meta)
		rows = append(rows, r.fill(line, w))
	}
	for len(rows) < m.bodyHeight() {
		rows = append(rows, k.pad(w))
	}
	return rows
}
