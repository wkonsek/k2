package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDefaultTheme(t *testing.T) {
	for _, tc := range []struct{ name, in string }{
		{"missing", ""},
		{"existing", "# my config\ntheme: nord\n\nui:\n  borders: square\n  context_themes:\n    - {context: prod-eu-1, theme: dracula}\n"},
		{"no theme", "ui:\n  borders: square\n"},
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if tc.in != "" {
			if err := os.WriteFile(path, []byte(tc.in), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := WriteDefaultTheme(path, "gruvbox", "theme"); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		b, _ := os.ReadFile(path)
		c, w := Parse(b)
		if len(w) != 0 || c.Theme != "gruvbox" || c.UI.Background != "theme" {
			t.Fatalf("%s: theme %q bg %q warnings %v\n%s", tc.name, c.Theme, c.UI.Background, w, b)
		}
		if tc.name == "existing" && c.ThemeFor("", "prod-eu-1") != "dracula" {
			t.Fatalf("context themes lost:\n%s", b)
		}
	}
	if err := WriteDefaultTheme(filepath.Join(t.TempDir(), "c.yaml"), "nope", ""); err == nil {
		t.Fatal("unknown theme accepted")
	}
}
