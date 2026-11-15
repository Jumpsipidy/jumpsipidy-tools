package main

import (
	"math"
	"math/rand"
	"strings"

	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"
)

// "ANSI Shadow" style letters, 6 rows each.
var glyphs = map[rune][6]string{
	'J': {"     ██╗", "     ██║", "     ██║", "██   ██║", "╚█████╔╝", " ╚════╝ "},
	'U': {"██╗   ██╗", "██║   ██║", "██║   ██║", "██║   ██║", "╚██████╔╝", " ╚═════╝ "},
	'M': {"███╗   ███╗", "████╗ ████║", "██╔████╔██║", "██║╚██╔╝██║", "██║ ╚═╝ ██║", "╚═╝     ╚═╝"},
	'P': {"██████╗ ", "██╔══██╗", "██████╔╝", "██╔═══╝ ", "██║     ", "╚═╝     "},
	'S': {"███████╗", "██╔════╝", "███████╗", "╚════██║", "███████║", "╚══════╝"},
	'I': {"██╗", "██║", "██║", "██║", "██║", "╚═╝"},
	'D': {"██████╗ ", "██╔══██╗", "██║  ██║", "██║  ██║", "██████╔╝", "╚═════╝ "},
	'Y': {"██╗   ██╗", "╚██╗ ██╔╝", " ╚████╔╝ ", "  ╚██╔╝  ", "   ██║   ", "   ╚═╝   "},
}

const logoWord = "JUMPSIPIDY"

// logoCells returns the 6 logo rows as runes plus, per column, which letter it belongs to.
func logoCells() ([6][]rune, []int) {
	var rows [6][]rune
	var owner []int
	for li, ch := range logoWord {
		g := glyphs[ch]
		w := len([]rune(g[0]))
		for r := 0; r < 6; r++ {
			rows[r] = append(rows[r], []rune(g[r])...)
		}
		for c := 0; c < w; c++ {
			owner = append(owner, li)
		}
	}
	return rows, owner
}

var palette = buildPalette()

func buildPalette() []colorful.Color {
	stops := []string{"#00E5FF", "#5B8CFF", "#A855F7", "#FF4FD8", "#A855F7", "#5B8CFF"}
	var p []colorful.Color
	for i := range stops {
		a, _ := colorful.Hex(stops[i])
		b, _ := colorful.Hex(stops[(i+1)%len(stops)])
		for k := 0; k < 16; k++ {
			p = append(p, a.BlendLuv(b, float64(k)/16).Clamped())
		}
	}
	return p
}

// grad picks a color that sweeps across columns over time.
func grad(col, frame int) lipgloss.Color {
	return lipgloss.Color(palette[((col*2+frame*3)%len(palette)+len(palette))%len(palette)].Hex())
}

// gradText paints s with the moving gradient.
func gradText(s string, frame int, bold bool) string {
	var b strings.Builder
	for i, r := range []rune(s) {
		st := lipgloss.NewStyle().Foreground(grad(i, frame)).Bold(bold)
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

const glitch = "░▒▓█▚▞"

// renderLogo draws the logo with letters glitching in one by one.
func renderLogo(frame int, revealAll bool) string {
	rows, owner := logoCells()
	gl := []rune(glitch)
	var out []string
	for r := 0; r < 6; r++ {
		var b strings.Builder
		for c, ch := range rows[r] {
			li := owner[c]
			start := li * 3
			switch {
			case ch == ' ':
				b.WriteRune(' ')
			case !revealAll && frame < start:
				b.WriteRune(' ')
			case !revealAll && frame < start+6:
				b.WriteString(lipgloss.NewStyle().Foreground(grad(c, frame)).Faint(true).Render(string(gl[rand.Intn(len(gl))])))
			default:
				// a bright "shine" band sweeps across every ~4 seconds
				shine := math.Abs(float64(c)-float64(frame%80)*1.2) < 2.5
				st := lipgloss.NewStyle().Foreground(grad(c, frame)).Bold(true)
				if shine {
					st = st.Foreground(lipgloss.Color("#FFFFFF"))
				}
				b.WriteString(st.Render(string(ch)))
			}
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

func logoWidth() int {
	rows, _ := logoCells()
	return len(rows[0])
}
