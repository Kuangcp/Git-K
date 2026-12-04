package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// tabScrollRoom is the slack the tab row leaves for the horizontal
	// scrollbar: 5 DIPs above and below, so the 2 DIP thumb (inset 2 into
	// its 6 DIP track) stays clear of a tab's border.
	tabScrollRoom float32 = 10
	// tabScrollbarLinger is how long the bar stays visible after the last
	// scroll, like db-g's console tabs.
	tabScrollbarLinger = 2 * time.Second
)

// tabBar scrolls the tab row sideways when the tabs do not fit. The row
// follows db-g's console tabs: a horizontal scroll container with a thin
// bar that lingers for a moment, vertical wheel scrolling moved to the
// horizontal axis, and the active tab scrolled into view when it changes.
func (a *App) tabBar(c *ui.Context) {
	t := c.Theme()
	// Tabs are the main way between repositories; keep them big enough to
	// read at a glance instead of relying on the base font size.
	size := t.FontSize + 2

	now := c.Now()
	// Dragging the thumb bypasses HandleInput, so a changing offset is what
	// keeps the bar alive while the pointer holds it.
	if a.tabScroll.X != a.tabScrollSeen {
		a.tabScrollSeen = a.tabScroll.X
		a.tabScrollUntil = now.Add(tabScrollbarLinger)
	}
	shown := now.Before(a.tabScrollUntil)
	if shown {
		// Schedule a frame to hide the bar once the linger runs out.
		c.After(a.tabScrollUntil.Sub(now))
	}
	// Hide only by color: turning ScrollbarAxes off mid-drag would cancel
	// the drag. The color must be non-zero, as a zero Color follows the
	// theme.
	barStyle := ui.ScrollbarStyle{ThumbWidth: 2, TrackWidth: 6}
	if !shown {
		invisible := ui.RGBA(255, 255, 255, 0)
		barStyle.Thumb, barStyle.Hover, barStyle.Active, barStyle.Track = invisible, invisible, invisible, invisible
	}

	// Bring the active tab into view only when the active tab changed, so
	// scrolling away from it by hand sticks.
	key := ""
	if a.active >= 0 && a.active < len(a.tabs) {
		key = a.tabs[a.active].key
	}
	reveal := key != "" && key != a.tabShownKey
	a.tabShownKey = key

	closeAt := -1
	ui.Row(c).Height(44).PaddingX(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		sc := ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Gap(6).
			AlignItems(ui.Center).
			TrackScroll(&a.tabScroll).
			KeepScrollbars(shown).
			ScrollbarAxes(true, false).
			ScrollbarStyle(barStyle).
			Padding(tabScrollRoom/2, 0)
		// The row scrolls only sideways: turn the vertical wheel into
		// horizontal scrolling so Shift is not needed. Horizontal wheel and
		// trackpad input go to the container itself. At either end the
		// event is left for the outer view.
		sc.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll {
				return false
			}
			a.tabScrollUntil = now.Add(tabScrollbarLinger)
			if ev.DX != 0 || ev.DY == 0 {
				return false
			}
			x := a.tabScroll.X + ev.DY
			if x < 0 {
				x = 0
			}
			if x > a.tabScroll.MaxX {
				x = a.tabScroll.MaxX
			}
			if x == a.tabScroll.X {
				return false
			}
			a.tabScroll.X = x
			return true
		})
		sc.Children(func() {
			for i, tab := range a.tabs {
				name := tab.root.repo.Name
				// Only the active tab's label is colored: accent fills from
				// the Lobe dark theme are near-white, too loud for a tab bar.
				bg, fg := t.Surface, t.Text
				if i == a.active {
					bg, fg = t.SurfaceHover, activeTabColor(t)
				}
				// Name and close are two buttons whose meeting borders are
				// dropped: together they read as one tab.
				grp := ui.Row(c).Gap(0)
				if reveal && i == a.active {
					grp.ScrollIntoView()
				}
				grp.Children(func() {
					label := ui.Button(c, name).Height(32).PaddingX(14).
						FontSize(size).
						Background(bg).TextColor(fg).
						BorderWidth(1, 0, 1, 1).BorderColor(t.Border).
						Radius(t.Radius, 0, 0, t.Radius).
						Tooltip(tab.root.repo.Root)
					if label.Clicked() {
						a.activate(i)
						c.Invalidate()
					}
					close := ui.Button(c, "×").Height(32).PaddingX(9).
						FontSize(size).
						Background(bg).TextColor(t.TextMuted).
						BorderWidth(1, 1, 1, 0).BorderColor(t.Border).
						Radius(0, t.Radius, t.Radius, 0).
						Tooltip("关闭标签")
					if close.Clicked() {
						closeAt = i
					}
				})
			}
		})
	})
	if closeAt >= 0 {
		a.closeAt(closeAt)
		c.Invalidate()
	}
}

// activeTabColor is the cyan that marks the active tab's name. It follows
// the window background so the name stays readable in both modes: Lobe's
// accent is near-white in dark themes, which made a filled tab too bright.
func activeTabColor(t *ui.Theme) ui.Color {
	bg := t.Background
	if 299*int(bg.R)+587*int(bg.G)+114*int(bg.B) < 128*1000 {
		return ui.Hex("#22d3ee")
	}
	return ui.Hex("#0e7490")
}
