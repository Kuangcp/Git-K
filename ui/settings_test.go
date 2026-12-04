package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The About section shows the version and the manual update check.
func TestSettingsShowsAbout(t *testing.T) {
	app := NewApp(nil)
	app.settingsOpen = true
	app.settingsTab = 3
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	for _, want := range []string{"关于", "Git-K", "检查更新"} {
		if !tt.HasText(want) {
			t.Fatalf("settings missing %q: %v", want, tt.Texts())
		}
	}
}
