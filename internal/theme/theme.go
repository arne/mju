package theme

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"

	"charm.land/lipgloss/v2"
)

// Theme holds fjordxy's colour tiers; see fjordxy's STYLE.me.md for their use.
type Theme struct {
	Bg, Surface, Rule, Dim, Label, Fg         color.Color
	Accent, Info, Warning, Positive, Negative color.Color
}

var bases = map[string]string{
	"bg":       "#141210",
	"surface":  "#1a1815",
	"rule":     "#2c2924",
	"dim":      "#4a4640",
	"label":    "#857e75",
	"fg":       "#ede8de",
	"accent":   "#4a9f82",
	"info":     "#5a8fcc",
	"warning":  "#e07800",
	"positive": "#48a068",
	"negative": "#d95050",
}

// Load reads the active fjordxy palette, falling back to bases.
func Load() Theme {
	tokens := map[string]string{}
	for k, v := range bases {
		tokens[k] = v
	}
	if b, err := os.ReadFile(shellPath()); err == nil {
		var live map[string]string
		if json.Unmarshal(b, &live) == nil {
			for k, v := range live {
				if _, ok := tokens[k]; ok && v != "" {
					tokens[k] = v
				}
			}
		}
	}
	c := func(k string) color.Color { return lipgloss.Color(tokens[k]) }
	return Theme{
		Bg: c("bg"), Surface: c("surface"), Rule: c("rule"), Dim: c("dim"),
		Label: c("label"), Fg: c("fg"), Accent: c("accent"), Info: c("info"),
		Warning: c("warning"), Positive: c("positive"), Negative: c("negative"),
	}
}

func shellPath() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, _ := os.UserHomeDir()
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "fjordxy", "current", "shell.json")
}
