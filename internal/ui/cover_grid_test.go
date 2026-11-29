package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestCoverGridLayoutMetrics(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	const w, h = 130, 36
	layout := m.coverLayout(w, h)
	if !layout.grid {
		t.Fatal("130x36 should use the grid")
	}
	if layout.nowPlaying.left != 1 || layout.nowPlaying.top != 1 {
		t.Fatalf("now-playing origin = %d,%d, want 1,1", layout.nowPlaying.left, layout.nowPlaying.top)
	}
	if got, want := layout.bodyH, h-1-layout.playerH-2; got != want {
		t.Fatalf("body height = %d, want %d", got, want)
	}
	if layout.playerTop != 1+layout.bodyH {
		t.Fatalf("player top = %d, want %d", layout.playerTop, 1+layout.bodyH)
	}
	for name, pane := range map[string]coverPane{
		"now playing": layout.nowPlaying,
		"visualizer":  layout.visualizer,
		"up next":     layout.upNext,
	} {
		if pane.height != layout.bodyH {
			t.Fatalf("%s height = %d, want %d", name, pane.height, layout.bodyH)
		}
	}
	if got, want := layout.nowPlaying.width+layout.visualizer.width+layout.upNext.width+2, w-2; got != want {
		t.Fatalf("column widths sum to %d, want %d", got, want)
	}
	if layout.visualizer.left != layout.nowPlaying.left+layout.nowPlaying.width+1 {
		t.Fatalf("visualizer origin = %d, want %d", layout.visualizer.left, layout.nowPlaying.left+layout.nowPlaying.width+1)
	}
	if layout.upNext.left != layout.visualizer.left+layout.visualizer.width+1 {
		t.Fatalf("up-next origin = %d, want %d", layout.upNext.left, layout.visualizer.left+layout.visualizer.width+1)
	}
	if layout.upNext.left+layout.upNext.width != w-1 {
		t.Fatalf("grid right edge = %d, want %d", layout.upNext.left+layout.upNext.width, w-1)
	}
	if layout.nowPlaying.width < 30 || layout.visualizer.width < 26 || layout.upNext.width < 30 {
		t.Fatalf("panes too narrow: %+v", layout)
	}
	if layout.art.width <= 0 || layout.art.height <= 0 {
		t.Fatalf("art pane = %+v", layout.art)
	}
	if !coverPaneContains(layout.nowPlaying, layout.art.left, layout.art.top) {
		t.Fatalf("art %+v escapes the now-playing pane %+v", layout.art, layout.nowPlaying)
	}
	if layout.art.top != layout.nowPlaying.top+1 {
		t.Fatalf("art top = %d, want %d", layout.art.top, layout.nowPlaying.top+1)
	}
	if layout.art.left < layout.nowPlaying.left+2 || layout.art.left+layout.art.width > layout.nowPlaying.left+layout.nowPlaying.width-2 {
		t.Fatalf("art %+v is not inside the pane inner area", layout.art)
	}
}

func TestCoverGridPanesPresent(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36

	frame := ansi.Strip(m.renderCover(130, 36))
	for _, want := range []string{
		"NOW PLAYING",
		"SPECTRUM",
		"VISUALIZER",
		"UP NEXT",
		"PLAYER",
		"Night Drive",
		"Aurora",
		"vol 80%",
		"queue 1/3",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("cover grid is missing %q:\n%s", want, frame)
		}
	}
	lines := strings.Split(frame, "\n")
	if len(lines) != 36 {
		t.Fatalf("lines = %d, want 36", len(lines))
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != 130 {
			t.Fatalf("line %d width = %d, want 130\n%s", i, got, line)
		}
	}
}

// TestCoverReusesMainWindowPanes proves that the left panel and the bottom bar
// are the exact widgets from the main screen instead of look-alikes.
func TestCoverReusesMainWindowPanes(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)

	frame := strings.Split(ansi.Strip(m.renderCover(130, 36)), "\n")
	pane := strings.Split(ansi.Strip(m.renderNowPlayingPane(layout.nowPlaying.width, layout.nowPlaying.height)), "\n")
	if len(pane) != layout.bodyH {
		t.Fatalf("now-playing pane lines = %d, want %d", len(pane), layout.bodyH)
	}
	indent := strings.Repeat(" ", layout.nowPlaying.left)
	for i, want := range pane {
		if got := frame[1+i]; !strings.HasPrefix(got, indent+want) {
			t.Fatalf("cover row %d does not start with the main-screen now-playing pane:\ngot  %q\nwant %q", i, got, indent+want)
		}
	}

	player := strings.Split(ansi.Strip(m.renderPlayer(130)), "\n")
	for i, want := range player {
		row := layout.playerTop + i
		if row >= len(frame) {
			t.Fatalf("player row %d escapes the frame", i)
		}
		if got := frame[row]; got != want {
			t.Fatalf("cover player row %d = %q, want %q", i, got, want)
		}
	}
}

func TestCoverVisualizerVariants(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)

	seen := make(map[string]bool, coverAnimCount)
	for a := coverAnim(0); a < coverAnimCount; a++ {
		m.coverAnim = a
		box := m.renderVisualizer(layout.visualizer.width, layout.visualizer.height)
		lines := strings.Split(box, "\n")
		if len(lines) != layout.visualizer.height {
			t.Fatalf("%s: visualizer lines = %d, want %d", a.name(), len(lines), layout.visualizer.height)
		}
		for i, line := range lines {
			if got := ansi.StringWidth(line); got != layout.visualizer.width {
				t.Fatalf("%s: line %d width = %d, want %d", a.name(), i, got, layout.visualizer.width)
			}
		}
		label := strings.ToUpper(a.name())
		if !strings.Contains(ansi.Strip(box), label) {
			t.Fatalf("%s: pane title is missing %q:\n%s", a.name(), label, ansi.Strip(box))
		}
		seen[a.name()] = true
	}
	if len(seen) != int(coverAnimCount) {
		t.Fatalf("variants = %v, want %d unique", seen, coverAnimCount)
	}
}

func TestCoverVisualizerFrameChars(t *testing.T) {
	defer SetGlyphMode(GlyphsFull)
	SetGlyphMode(GlyphsASCII)
	const w, h = 61, 24
	renderers := map[coverAnim]func() []string{
		animDonut:   func() []string { return renderDonut(w, h, 7) },
		animCube:    func() []string { return renderCube(w, h, 7) },
		animSphere:  func() []string { return renderSphere(w, h, 7) },
		animHelix:   func() []string { return renderHelix(w, h, 7) },
		animSpiral:  func() []string { return renderSpiral(w, h, 7, 0.4) },
		animStars:   func() []string { return renderStars(w, h, 7) },
		animPlasma:  func() []string { return renderPlasma(w, h, 7, 0.4) },
		animRipples: func() []string { return renderRipples(w, h, 7, 0.4) },
		animRain:    func() []string { return renderRain(w, h, 7, 0.4) },
	}
	for a := coverAnim(0); a < coverAnimCount; a++ {
		render, ok := renderers[a]
		if !ok {
			t.Fatalf("%s has no renderer in this test", a.name())
		}
		lines := render()
		if len(lines) != h {
			t.Fatalf("%s: lines = %d, want %d", a.name(), len(lines), h)
		}
		drawn := false
		for i, line := range lines {
			if got := ansi.StringWidth(line); got > w {
				t.Fatalf("%s: line %d width = %d, want <= %d", a.name(), i, got, w)
			}
			plain := ansi.Strip(line)
			if strings.TrimSpace(plain) != "" {
				drawn = true
			}
			for _, r := range plain {
				if r < 0x20 || r > 0x7e {
					t.Fatalf("%s: line %d contains non-ASCII rune %q", a.name(), i, r)
				}
			}
		}
		if !drawn {
			t.Fatalf("%s rendered an empty frame", a.name())
		}
	}
}

func TestCoverVisualizerCyclesWithKey(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	m.coverAnim = animDonut

	for i := 1; i <= int(coverAnimCount); i++ {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
		m = next.(*Model)
		want := coverAnim(i) % coverAnimCount
		if m.coverAnim != want {
			t.Fatalf("after %d presses visualizer = %s, want %s", i, m.coverAnim.name(), want.name())
		}
	}
	if !m.coverMode {
		t.Fatal("cycling the visualizer should not close cover mode")
	}

	// Shift+V walks the list backwards and wraps around.
	m.coverAnim = animDonut
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'V'}})
	m = next.(*Model)
	if m.coverAnim != coverAnimCount-1 {
		t.Fatalf("backwards from the first variant landed on %s, want %s",
			m.coverAnim.name(), (coverAnimCount - 1).name())
	}
}

func TestCoverVisualizerCyclesWithClick(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)
	before := m.coverAnim
	m.Update(tea.MouseMsg{
		X:      layout.visualizer.left + layout.visualizer.width/2,
		Y:      layout.visualizer.top + layout.visualizer.height/2,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	if m.coverAnim == before {
		t.Fatal("clicking the visualizer did not cycle it")
	}
	if !m.coverMode {
		t.Fatal("clicking the visualizer should not close cover mode")
	}
}

func TestCoverPlayerProgressClick(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	m.ended = true
	m.duration = 200 * time.Second
	layout := m.coverLayout(130, 36)
	start, barWidth := m.playerProgressGeometry(130)
	if barWidth < 1 {
		t.Fatal("empty progress bar")
	}
	m.Update(tea.MouseMsg{
		X:      start + barWidth/2,
		Y:      layout.playerTop + 3,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	if m.position < 90*time.Second || m.position > 110*time.Second {
		t.Fatalf("position = %v, want about 100s", m.position)
	}
}

func TestCoverPlayerVolumeClick(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)
	start, end := m.volumeBarBounds(130)
	if start < 0 || end <= start {
		t.Fatalf("volume slider bounds = %d..%d", start, end)
	}
	m.Update(tea.MouseMsg{
		X:      start + (end-start)/2,
		Y:      layout.playerTop + 1,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	if m.volume < 45 || m.volume > 55 {
		t.Fatalf("volume = %d, want about 50", m.volume)
	}
	m.Update(tea.MouseMsg{
		X:      start - 1,
		Y:      layout.playerTop + 1,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	if m.volume >= 50 {
		t.Fatalf("volume minus did not decrease volume: %d", m.volume)
	}
}

func TestCoverPlayerTransportClick(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	m.ended = true
	layout := m.coverLayout(130, 36)
	controls := m.playerTitleLayout(maxInt(1, 130-4))
	x := playerContentX + controls.playStart
	m.Update(tea.MouseMsg{
		X:      x,
		Y:      layout.playerTop + 1,
		Button: tea.MouseButtonLeft,
		Action: tea.MouseActionPress,
	})
	if m.ended {
		t.Fatal("clicking play in the cover player did not reach togglePlay")
	}
	if !m.coverMode {
		t.Fatal("clicking the transport should not close cover mode")
	}
}

func TestCoverHintsMentionVisualizer(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	frame := ansi.Strip(m.renderCover(130, 36))
	if !strings.Contains(frame, "v visualizer") {
		t.Fatalf("hint line is missing the visualizer key:\n%s", frame)
	}
}

func TestCoverGridBreakpoints(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	cases := []struct {
		w, h int
		grid bool
	}{
		{130, 36, true},
		{110, 32, true},
		{100, 30, true},
		{92, 26, true},
		{90, 26, true},
		{88, 26, false},
		{87, 24, false},
		{84, 24, false},
		{72, 20, false},
		{60, 24, false},
		{130, 22, true},
		{130, 20, false},
		{130, 18, false},
		{200, 20, false},
	}
	for _, tc := range cases {
		got := m.coverLayout(tc.w, tc.h).grid
		if got != tc.grid {
			t.Fatalf("%dx%d grid = %v, want %v", tc.w, tc.h, got, tc.grid)
		}
		m.coverMode = true
		m.width, m.height = tc.w, tc.h
		assertFrame(t, m, "cover-grid-breakpoint")
		frame := m.renderCover(tc.w, tc.h)
		if tc.grid {
			for _, want := range []string{"NOW PLAYING", "VISUALIZER", "UP NEXT", "PLAYER"} {
				if !strings.Contains(frame, want) {
					t.Fatalf("%dx%d grid is missing %q:\n%s", tc.w, tc.h, want, frame)
				}
			}
		} else {
			for _, unwanted := range []string{"VISUALIZER", "UP NEXT"} {
				if strings.Contains(frame, unwanted) {
					t.Fatalf("%dx%d compact layout should not show %q:\n%s", tc.w, tc.h, unwanted, frame)
				}
			}
			if !strings.Contains(frame, "PLAYER") {
				t.Fatalf("%dx%d compact layout is missing the player bar:\n%s", tc.w, tc.h, frame)
			}
		}
	}
}

func TestCoverGridResize(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	for _, size := range [][2]int{{130, 36}, {110, 32}, {100, 30}, {92, 26}, {91, 26}, {88, 24}, {60, 24}, {92, 26}} {
		m.width, m.height = size[0], size[1]
		m.resizeInputs()
		assertFrame(t, m, "cover-grid-resize")
	}
}

// addQueueTracks appends unique tracks to the library and the queue so the
// UP NEXT panel can be tested with more rows than a single screen.
func addQueueTracks(m *Model, n int) {
	dir := filepath.Dir(m.tracks[0].Path)
	for i := 0; i < n; i++ {
		track := m.tracks[i%len(m.tracks)]
		track.Path = filepath.Join(dir, fmt.Sprintf("extra-%03d.mp3", i))
		track.Title = fmt.Sprintf("Extra %03d", i)
		m.tracks = append(m.tracks, track)
		m.queue = append(m.queue, track.Path)
	}
	m.rebuildVisible("")
}

func TestCoverUpNextFillsHeight(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	addQueueTracks(m, 40)
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)
	limit := m.coverUpNextLimit(layout.upNext)
	if limit != layout.upNext.height-4 {
		t.Fatalf("up next limit = %d, want pane height - 4 = %d", limit, layout.upNext.height-4)
	}
	tracks := m.upNextTracks(limit)
	if len(tracks) != limit {
		t.Fatalf("visible tracks = %d, want %d", len(tracks), limit)
	}

	frame := ansi.Strip(m.renderCover(130, 36))
	wantMore := fmt.Sprintf("+%d more", len(m.queue)-1-limit)
	if !strings.Contains(frame, wantMore) {
		t.Fatalf("queue footer is missing %q:\n%s", wantMore, frame)
	}
	footerY := layout.upNext.top + 1 + 1 + len(tracks)
	if _, ok := m.coverUpNextTrackAt(layout.upNext, layout.upNext.left+2, footerY); ok {
		t.Fatal("the queue footer should not be clickable")
	}
}

func TestCoverUpNextEndOfQueueFooter(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	frame := ansi.Strip(m.renderCover(130, 36))
	if !strings.Contains(frame, "End of queue") {
		t.Fatalf("short queue should end with an explicit footer:\n%s", frame)
	}
	if strings.Contains(frame, "more") {
		t.Fatalf("short queue should not advertise hidden tracks:\n%s", frame)
	}
}

func TestCoverUpNextHitbox(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)
	if !layout.grid {
		t.Fatal("expected grid")
	}
	tracks := m.upNextTracks(m.coverUpNextLimit(layout.upNext))
	if len(tracks) < 2 {
		t.Fatalf("up next = %d tracks, want at least 2", len(tracks))
	}
	got, ok := m.coverUpNextTrackAt(layout.upNext, layout.upNext.left+2, layout.upNext.top+2)
	if !ok || got.Title != tracks[0].Title {
		t.Fatalf("first row = %+v, %v, want %q", got, ok, tracks[0].Title)
	}
	got, ok = m.coverUpNextTrackAt(layout.upNext, layout.upNext.left+2, layout.upNext.top+3)
	if !ok || got.Title != tracks[1].Title {
		t.Fatalf("second row = %+v, %v, want %q", got, ok, tracks[1].Title)
	}
	if _, ok := m.coverUpNextTrackAt(layout.upNext, layout.upNext.left+2, layout.upNext.top+1); ok {
		t.Fatal("the position header should not be a track row")
	}
	if idx := m.queueIndexFor(got.Path); idx != 2 {
		t.Fatalf("queue index = %d, want 2", idx)
	}
}

func TestCoverGridSpectrumBarCount(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	layout := m.coverLayout(130, 36)
	// Only the now-playing pane draws a spectrum in cover mode.
	want := (layout.nowPlaying.width - 4) / 2
	if want < 4 {
		want = 4
	}
	if got := m.spectrumBarCount(); got != want {
		t.Fatalf("spectrum bars = %d, want %d", got, want)
	}
	m.width, m.height = 180, 45
	layout = m.coverLayout(180, 45)
	want = (layout.nowPlaying.width - 4) / 2
	if got := m.spectrumBarCount(); got != want {
		t.Fatalf("wide spectrum bars = %d, want %d", got, want)
	}
	m.width, m.height = 60, 24
	if got, want := m.spectrumBarCount(), maxInt(4, (60-4)/2); got != want {
		t.Fatalf("compact cover bars = %d, want %d", got, want)
	}
}

func TestSpectrumResampleCoversFullRange(t *testing.T) {
	levels := []float64{0, 1, 0, 0, 1, 0}
	out := resampleLevels(levels, 4)
	if len(out) != 4 {
		t.Fatalf("resampled length = %d, want 4", len(out))
	}
	if out[0] != levels[0] || out[len(out)-1] != levels[len(levels)-1] {
		t.Fatalf("edges not preserved: %v", out)
	}
	if out[1] <= 0.2 || out[1] >= 0.5 || out[2] <= 0.2 || out[2] >= 0.5 {
		t.Fatalf("inner samples are not interpolated: %v", out)
	}
	if got := resampleLevels(levels, len(levels)); len(got) != len(levels) {
		t.Fatalf("same-width resample changed the length: %d", len(got))
	}

	wide := make([]float64, 40)
	for i := range wide {
		wide[i] = 0.8
	}
	wide[len(wide)-1] = 1
	last := resampleLevels(wide, 10)
	if last[len(last)-1] != 1 {
		t.Fatalf("the high end of the spectrum was dropped: %v", last)
	}
}

func TestCoverGridHintsAreLastLines(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 120, 30
	lines := strings.Split(m.renderCover(120, 30), "\n")
	if len(lines) != 30 {
		t.Fatalf("lines = %d, want 30", len(lines))
	}
	for i := 28; i < len(lines); i++ {
		if strings.Contains(lines[i], "PLAYER") || strings.Contains(lines[i], "UP NEXT") {
			t.Fatalf("stale pane title after hints on line %d:\n%s", i, strings.Join(lines, "\n"))
		}
	}
}

func TestCoverUpNextHidesClickHintWhenEmpty(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.coverMode = true
	m.width, m.height = 130, 36
	m.queue = nil
	frame := m.renderCover(130, 36)
	if strings.Contains(frame, "click to play") {
		t.Fatalf("empty up-next should not advertise click to play:\n%s", frame)
	}
	if !strings.Contains(strings.ToLower(frame), "queue empty") {
		t.Fatalf("empty queue message missing:\n%s", frame)
	}
}
