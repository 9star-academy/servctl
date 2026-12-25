package ui

import (
	"io"
	"os"
	"strings"
)

const LogoRaw = "" +
	"███████╗███████╗██████╗ ██╗   ██╗ ██████╗████████╗██╗     \n" +
	"██╔════╝██╔════╝██╔══██╗██║   ██║██╔════╝╚══██╔══╝██║     \n" +
	"███████╗█████╗  ██████╔╝██║   ██║██║        ██║   ██║     \n" +
	"╚════██║██╔══╝  ██╔══██╗╚██╗ ██╔╝██║        ██║   ██║     \n" +
	"███████║███████╗██║  ██║ ╚████╔╝ ╚██████╗   ██║   ███████╗\n" +
	"╚══════╝╚══════╝╚═╝  ╚═╝  ╚═══╝   ╚═════╝   ╚═╝   ╚══════╝"

// Palette defines ANSI SGR codes for servctl (Steel Cobalt #5FA8E8).
type Palette struct {
	Enabled bool
	Accent  string
	Shadow  string
	Bold    string
	Dim     string
	OK      string
	Err     string
	Warn    string
	RowHi   string
}

func ForWriter(w io.Writer) Palette {
	f, ok := w.(*os.File)
	if !ok {
		return Palette{}
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return Palette{}
	}
	return Choose(true, os.Getenv("TERM"), os.Getenv("COLORTERM"), os.Getenv("NO_COLOR") != "")
}

func IsTTY(v any) bool {
	f, ok := v.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func Choose(tty bool, term, colorterm string, noColor bool) Palette {
	if !tty || term == "" || term == "dumb" || noColor {
		return Palette{}
	}
	switch {
	case colorterm == "truecolor" || colorterm == "24bit" || term == "xterm-kitty" || term == "xterm-ghostty" || strings.Contains(term, "direct"):
		// servctl signature palette: Slate Charcoal #14171C + Steel Cobalt #5FA8E8
		return Palette{
			Enabled: true,
			Accent:  "38;2;95;168;232",
			Shadow:  "38;2;46;82;114",
			Bold:    "1;38;2;230;235;242",
			Dim:     "38;2;111;125;143",
			OK:      "38;2;108;194;147",
			Err:     "38;2;223;108;117",
			Warn:    "38;2;221;179;104",
			RowHi:   "48;2;31;40;51",
		}
	case strings.Contains(term, "256color"):
		return Palette{
			Enabled: true,
			Accent:  "38;5;74",
			Shadow:  "38;5;24",
			Bold:    "1;38;5;255",
			Dim:     "38;5;244",
			OK:      "38;5;114",
			Err:     "38;5;167",
			Warn:    "38;5;179",
			RowHi:   "48;5;235",
		}
	default:
		return Palette{
			Enabled: true,
			Accent:  "36",
			Shadow:  "90",
			Bold:    "1;37",
			Dim:     "90",
			OK:      "32",
			Err:     "31",
			Warn:    "33",
			RowHi:   "100",
		}
	}
}

func (p Palette) Paint(text, code string) string {
	if !p.Enabled || code == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (p Palette) Rule(width int) string {
	if width <= 0 {
		width = 76
	}
	return p.Paint(strings.Repeat("─", width), p.Dim)
}

func (p Palette) RenderLogo() string {
	if !p.Enabled {
		return LogoRaw
	}
	var b strings.Builder
	b.Grow(len(LogoRaw) * 2)
	for _, r := range LogoRaw {
		switch r {
		case '█':
			b.WriteString("\x1b[")
			b.WriteString(p.Accent)
			b.WriteString("m█\x1b[0m")
		case '╔', '╗', '╚', '╝', '═', '║':
			b.WriteString("\x1b[")
			b.WriteString(p.Shadow)
			b.WriteString("m")
			b.WriteRune(r)
			b.WriteString("\x1b[0m")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
