package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestHeaderShowsCrumbsAndChips(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 130, 36
	m.shuffle = true
	m.repeat = "all"
	m.speed = 1.2
	m.filterKind = "artist"
	m.filterValue = "Aurora"
	m.rebuildVisible("")

	header := ansi.Strip(m.renderHeader(130))
	for _, want := range []string{"LIBRARY", "All tracks", "artist: Aurora", "shuffle", "all", "1.2x"} {
		if !strings.Contains(header, want) {
			t.Fatalf("header is missing %q: %q", want, header)
		}
	}
	if strings.Contains(header, "3 tracks") {
		t.Fatalf("header should not repeat the track counter: %q", header)
	}
	for i, line := range strings.Split(m.renderView(), "\n") {
		if got := ansi.StringWidth(line); got != 130 {
			t.Fatalf("header line %d width = %d, want 130", i, got)
		}
	}
}

func TestHeaderNarrowKeepsChipsCompact(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 90, 26
	m.shuffle = true
	m.speed = 1.2

	header := ansi.Strip(m.renderHeader(90))
	if strings.Contains(header, "LIBRARY") {
		t.Fatalf("narrow header should drop the library breadcrumb: %q", header)
	}
	if !strings.Contains(header, "All tracks") {
		t.Fatalf("narrow header lost the view name: %q", header)
	}
	if strings.Contains(header, "shuffle") {
		t.Fatalf("narrow header should use the compact shuffle chip: %q", header)
	}
}

func TestTrackListHeaderAndTwoLineRows(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 140, 40
	m.current = &m.tracks[0]

	frame := ansi.Strip(m.renderView())
	for _, want := range []string{"TITLE", "TIME"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("track list is missing %q:\n%s", want, frame)
		}
	}
	for _, unwanted := range []string{"ARTIST", "SRC"} {
		if strings.Contains(frame, unwanted) {
			t.Fatalf("track list should not show the %q column:\n%s", unwanted, frame)
		}
	}
	if !strings.Contains(frame, "▌") {
		t.Fatalf("the playing track has no accent bar:\n%s", frame)
	}
	// The artist sits on its own line under the title.
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		if strings.Contains(line, "Night Drive") {
			if i+1 >= len(lines) || !strings.Contains(lines[i+1], "Aurora") {
				t.Fatalf("artist is not under the title:\n%s", strings.Join(lines[i:i+2], "\n"))
			}
			return
		}
	}
	t.Fatalf("track title not found in the list:\n%s", frame)
}

func TestTrackListTwoLineClickSelectsTrack(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 140, 40
	if !m.twoLineTracks() {
		t.Fatal("140x40 should use two-line track rows")
	}
	if m.trackRowHeight() != 2 {
		t.Fatalf("track row height = %d, want 2", m.trackRowHeight())
	}
	cursor := 0
	// Track 0 title is row 3, its artist line is row 4; track 1 starts at 5.
	m.Update(tea.MouseMsg{X: 40, Y: 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.cursor != cursor {
		t.Fatalf("clicking the artist line of the first track selected %d, want %d", m.cursor, cursor)
	}
	m.Update(tea.MouseMsg{X: 40, Y: 6, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.cursor != 1 {
		t.Fatalf("clicking the artist line of the second track selected %d, want 1", m.cursor)
	}
}

func TestTrackListFallsBackToOneLine(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 110, 32
	if m.twoLineTracks() {
		t.Fatal("110x32 should use single-line track rows")
	}
	frame := ansi.Strip(m.renderView())
	if strings.Contains(frame, "ARTIST") {
		t.Fatalf("single-line list at this width should not use the artist column:\n%s", frame)
	}
	if !strings.Contains(frame, "Night Drive · Aurora") {
		t.Fatalf("single-line list should keep the artist inline:\n%s", frame)
	}
}

func TestTrackListWideSingleLineKeepsArtistColumn(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 136, 16
	if m.twoLineTracks() {
		t.Fatal("a short window should use single-line track rows")
	}
	frame := ansi.Strip(m.renderView())
	if !strings.Contains(frame, "ARTIST") {
		t.Fatalf("wide single-line list should keep the artist column:\n%s", frame)
	}
}

func TestTrackListNarrowDropsColumns(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	m.width, m.height = 92, 26

	frame := ansi.Strip(m.renderView())
	if strings.Contains(frame, "ARTIST") || strings.Contains(frame, "TITLE") {
		t.Fatalf("narrow list should drop the column header and its columns:\n%s", frame)
	}
	if !strings.Contains(frame, "3:21") {
		t.Fatalf("narrow list should keep the durations:\n%s", frame)
	}
}

func TestSidebarPlaylistsUseTwoLines(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	if _, err := m.playlists.Create("Nightcore"); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(ansi.Strip(m.renderSidebar(22, 22)), "\n")
	head := -1
	for i, line := range lines {
		if strings.Contains(line, "Nightcore") {
			head = i
			break
		}
	}
	if head < 0 {
		t.Fatalf("playlist row not found:\n%s", strings.Join(lines, "\n"))
	}
	if head+1 >= len(lines) || !strings.Contains(lines[head+1], "0 tracks") {
		t.Fatalf("playlist caption is not on the next line:\n%s", strings.Join(lines[head:head+2], "\n"))
	}
}

func TestSidebarPlaylistCaptionIsClickable(t *testing.T) {
	m, cleanup := testModel(t)
	defer cleanup()
	if _, err := m.playlists.Create("Nightcore"); err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 110, 32
	m.view = "all"

	// Row 7 is the playlist name, row 8 its caption: both open the playlist.
	m.Update(tea.MouseMsg{X: 4, Y: 8, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.view != "Nightcore" {
		t.Fatalf("clicking the playlist caption selected %q, want Nightcore", m.view)
	}
	m.view = "all"
	m.Update(tea.MouseMsg{X: 4, Y: 7, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.view != "Nightcore" {
		t.Fatalf("clicking the playlist name selected %q, want Nightcore", m.view)
	}
}
