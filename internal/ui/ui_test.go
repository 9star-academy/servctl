package ui

import (
	"strings"
	"testing"
)

func TestPaletteAndLogo(t *testing.T) {
	if Choose(false, "xterm-256color", "truecolor", false).Enabled {
		t.Fatal("non-tty must disable palette")
	}
	tc := Choose(true, "xterm-ghostty", "truecolor", false)
	if !tc.Enabled || !strings.Contains(tc.Accent, "95;168;232") {
		t.Fatalf("expected steel cobalt truecolor palette, got %+v", tc)
	}
	if !strings.Contains(tc.RenderLogo(), "\x1b[") {
		t.Fatal("expected ANSI sequences in logo")
	}
}
