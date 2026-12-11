package config

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func TestLogoTitleColorSetting(t *testing.T) {
	if Default().UI.LogoTitleColor != "context" {
		t.Fatalf("default %q", Default().UI.LogoTitleColor)
	}
	if c, w := Parse([]byte("ui:\n  logo_title_color: Accent\n")); len(w) != 0 || c.UI.LogoTitleColor != "accent" {
		t.Fatalf("accent: %q %v", c.UI.LogoTitleColor, w)
	}
	if c, w := Parse([]byte("ui:\n  logo_title_color: Context\n")); len(w) != 0 || c.UI.LogoTitleColor != "context" {
		t.Fatalf("context: %q %v", c.UI.LogoTitleColor, w)
	}
	c, w := Parse([]byte("ui:\n  logo_title_color: pink\n"))
	if c.UI.LogoTitleColor != "context" || len(w) != 1 || !strings.Contains(w[0], "ui.logo_title_color") {
		t.Fatalf("pink: %q %v", c.UI.LogoTitleColor, w)
	}
}

func TestLogoSetting(t *testing.T) {
	if Default().UI.Logo != "wordmark" {
		t.Fatalf("default %q", Default().UI.Logo)
	}
	if c, w := Parse([]byte("ui:\n  logo: Wordmark\n")); len(w) != 0 || c.UI.Logo != "wordmark" {
		t.Fatalf("wordmark: %q %v", c.UI.Logo, w)
	}
	if c, w := Parse([]byte("ui:\n  logo: Mountain\n")); len(w) != 0 || c.UI.Logo != "mountain" {
		t.Fatalf("mountain: %q %v", c.UI.Logo, w)
	}
	c, w := Parse([]byte("ui: {logo: volcano}"))
	if c.UI.Logo != "wordmark" || len(w) != 1 || !strings.Contains(w[0], `ui.logo: "volcano" is not one of wordmark, mountain (using wordmark)`) {
		t.Fatalf("volcano: %q %v", c.UI.Logo, w)
	}
}

func TestCustomTheme(t *testing.T) {
	in := `
theme: custom
colors:
  bg: "#111111"
  muted: "#888888"
  text: "#eeeeee"
  accent: "#88c0d0"
  accent2: "#81a1c1"
  accent3: "#5e81ac"
  danger: "#bf616a"
  ok: "#a3be8c"
  warn: "#ebcb8b"
  bright: "#ffffff"
  sel_bg: "#222222"
  sel_fg: "#eeeeee"
  light: false
`
	c, w := Parse([]byte(in))
	if len(w) != 0 || c.Theme != "custom" || c.Custom.Name != "custom" || c.Custom.Bg != lipgloss.Color("#111111") || c.Custom.Light {
		t.Fatalf("custom %+v %v", c.Custom, w)
	}
	if got := c.PaletteNamed("custom"); got.Accent != "#88c0d0" {
		t.Fatalf("palette %+v", got)
	}
	c, w = Parse([]byte("theme: custom\ncolors:\n  bg: \"#111111\"\n"))
	if c.Theme != "nord" || len(w) != 1 || !strings.Contains(w[0], "needs") {
		t.Fatalf("incomplete: theme %s %v", c.Theme, w)
	}
	c, w = Parse([]byte("theme: nord\ncolors:\n  bg: \"#111111\"\n"))
	if c.Theme != "nord" || c.Custom.Bg != "" || len(w) != 1 || !strings.Contains(w[0], "ignored") {
		t.Fatalf("ignored: %+v %v", c.Custom, w)
	}
}

func TestLogoTwinkleSetting(t *testing.T) {
	if !Default().UI.LogoTwinkle {
		t.Fatal("logo_twinkle should default to true")
	}
	c, w := Parse([]byte("ui:\n  logo_twinkle: false\n"))
	if len(w) != 0 || c.UI.LogoTwinkle {
		t.Fatalf("false: %v %v", c.UI.LogoTwinkle, w)
	}
	c, w = Parse([]byte("ui:\n  logo_twinkle: maybe\n"))
	if !c.UI.LogoTwinkle || len(w) != 1 || !strings.Contains(w[0], "ui.logo_twinkle") {
		t.Fatalf("maybe: %v %v", c.UI.LogoTwinkle, w)
	}
}

func TestErrorTTLSetting(t *testing.T) {
	if Default().UI.ErrorTTL != 24*time.Hour {
		t.Fatalf("default %s", Default().UI.ErrorTTL)
	}
	c, w := Parse([]byte("ui:\n  error_ttl: 1h\n"))
	if len(w) != 0 || c.UI.ErrorTTL != time.Hour {
		t.Fatalf("1h: %s %v", c.UI.ErrorTTL, w)
	}
	c, w = Parse([]byte("ui:\n  error_ttl: off\n"))
	if len(w) != 0 || c.UI.ErrorTTL != 0 {
		t.Fatalf("off: %s %v", c.UI.ErrorTTL, w)
	}
	c, w = Parse([]byte("ui:\n  error_ttl: 0\n"))
	if len(w) != 0 || c.UI.ErrorTTL != 0 {
		t.Fatalf("0: %s %v", c.UI.ErrorTTL, w)
	}
	c, w = Parse([]byte("ui:\n  error_ttl: forever\n"))
	if c.UI.ErrorTTL != 24*time.Hour || len(w) != 1 || !strings.Contains(w[0], "ui.error_ttl") {
		t.Fatalf("bad: %s %v", c.UI.ErrorTTL, w)
	}
}
