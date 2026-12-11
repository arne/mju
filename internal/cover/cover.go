package cover

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Render draws img as cols×rows terminal cells using upper half blocks:
// each cell shows two vertical pixels (foreground = top, background = bottom).
func Render(data []byte, cols, rows int) ([]string, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(image.Rect(0, 0, cols, rows*2))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)

	lines := make([]string, rows)
	var b strings.Builder
	for r := range rows {
		b.Reset()
		for c := range cols {
			t := dst.RGBAAt(c, r*2)
			u := dst.RGBAAt(c, r*2+1)
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", t.R, t.G, t.B, u.R, u.G, u.B)
		}
		b.WriteString("\x1b[0m")
		lines[r] = b.String()
	}
	return lines, nil
}

// Placeholder is an unstyled block shown while a cover loads or when there is none.
func Placeholder(cols, rows int) []string {
	line := strings.Repeat("░", cols)
	lines := make([]string, rows)
	for i := range lines {
		lines[i] = line
	}
	return lines
}
