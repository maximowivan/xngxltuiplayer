package ui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"tuiplay/internal/audio"
	"tuiplay/internal/model"
)

// View implements tea.Model.
func (m *Model) View() string {
	w, h := m.dims()
	return paintBackground(sanitizeFrame(m.renderView(), w, h), colBg)
}

func (m *Model) renderView() string {
	w, h := m.dims()
	if w < 54 || h < 16 {
		return m.renderTooSmall(w, h)
	}
	if m.loading || m.loadErr != nil {
		return m.renderLoading(w, h)
	}
	if m.modal != modalNone {
		return m.viewWithModal(w, h)
	}
	if m.coverMode {
		return m.renderCover(w, h)
	}

	_, _, contentH, _, _, _ := m.layout()
	header := m.renderHeader(w)
	content := m.renderContent(w, contentH)
	player := m.renderPlayer(w)
	hints := fitLine(m.renderHints(), w)
	toast := m.renderToastLine(w)

	return strings.Join([]string{header, content, player, hints, toast}, "\n")
}

// renderHeader draws the top bar: the logo, breadcrumbs of the current view
// and the playback state chips.
func (m *Model) renderHeader(w int) string {
	if m.coverMode {
		return m.renderCoverHeader(w)
	}
	left := gradientText(iconLogo+" xngxltuiplayer", colAccent, colAccent2)
	if crumbs := m.headerCrumbs(w); crumbs != "" {
		left += "   " + crumbs
	}
	return fitLine(padBetween(left, m.headerChips(w), w), w)
}

// headerCrumbs is the "where am I" part of the header: the view name plus the
// active filter or search.
func (m *Model) headerCrumbs(w int) string {
	parts := make([]string, 0, 5)
	if w >= 96 {
		parts = append(parts, dimStyle.Render("LIBRARY"), faintStyle.Render(" / "))
	}
	label := truncateText(cleanText(m.viewLabel()), maxInt(8, minInt(28, w/6)))
	parts = append(parts, textStyle.Render(label))
	if fl := m.filterLabel(); fl != "" {
		parts = append(parts, faintStyle.Render(" / "),
			accent2Style.Render(truncateText(cleanText(fl), 24)))
	}
	if m.search != "" {
		parts = append(parts, faintStyle.Render(" / "),
			accent2Style.Render("/"+truncateText(cleanText(m.search), 20)))
	}
	return strings.Join(parts, "")
}

// headerChips shows the playback state that is not already in the player bar:
// shuffle, repeat, speed and active downloads.
func (m *Model) headerChips(w int) string {
	compact := w < 100
	chip := func(icon, label string) string {
		if compact || label == "" {
			return accent2Style.Render(icon)
		}
		return accent2Style.Render(icon) + " " + dimStyle.Render(label)
	}
	sep := faintStyle.Render(currentGlyphs.Separator)
	chips := make([]string, 0, 4)
	if m.shuffle {
		chips = append(chips, chip(iconShuffle, "shuffle"))
	}
	if m.repeat != "off" {
		label := "all"
		if m.repeat == "one" {
			label = "one"
		}
		chips = append(chips, chip(iconRepeat, label))
	}
	if m.speed != 1 {
		chips = append(chips, accent2Style.Render(audio.SpeedLabel(m.speed)))
	}
	if active := m.mgr.ActiveCount(); active > 0 {
		label := fmt.Sprintf("%d", active)
		if compact {
			label = ""
		}
		chips = append(chips, chip(currentGlyphs.Down, label))
	}
	if len(chips) == 0 {
		return ""
	}
	return strings.Join(chips, sep)
}

// renderCoverHeader replaces the library counters with the playback state in
// cover mode, where the number of tracks in the library is irrelevant.
func (m *Model) renderCoverHeader(w int) string {
	left := gradientText(iconLogo+" xngxltuiplayer", colAccent, colAccent2)
	state := strings.ToUpper(m.playbackStateText())
	stateStyle := dimStyle
	if state == "PLAYING" {
		stateStyle = accent2Style
	}
	parts := []string{stateStyle.Render(state)}
	if m.speed != 1 {
		parts = append(parts, accent2Style.Render(audio.SpeedLabel(m.speed)))
	}
	parts = append(parts, dimStyle.Render(fmt.Sprintf("vol %d%%", m.volume)))
	if m.shuffle {
		parts = append(parts, dimStyle.Render("shuffle"))
	}
	right := strings.Join(parts, faintStyle.Render(currentGlyphs.Separator))
	return fitLine(padBetween(left, right, w), w)
}

func (m *Model) playbackStateText() string {
	switch {
	case m.current == nil:
		return "idle"
	case m.ended:
		return "ended"
	case !m.loaded:
		return "loading"
	case m.paused:
		return "paused"
	default:
		return "playing"
	}
}

func (m *Model) renderContent(w, height int) string {
	_, _, _, sidebarW, rightW, centerW := m.layout()
	panes := make([]string, 0, 3)
	if sidebarW > 0 {
		panes = append(panes, m.renderSidebar(sidebarW, height))
	}
	panes = append(panes, m.renderCenter(centerW, height))
	if rightW > 0 {
		panes = append(panes, m.renderRightPane(rightW, height))
	}
	return joinHorizontal(panes)
}

// sidebarPaneColors highlights the library pane when it owns the keyboard
// focus, so Tab is visible at a glance.
func (m *Model) sidebarPaneColors() (border, title lipgloss.Color) {
	if m.focus == focusSidebar {
		return colAccent, colAccent
	}
	return colFaint, colDim
}

// tracksPaneColors is the same for the track list pane.
func (m *Model) tracksPaneColors() (border, title lipgloss.Color) {
	if m.focus == focusTracks {
		return colAccent, colAccent
	}
	return colFaint, colDim
}

func joinHorizontal(panes []string) string {
	if len(panes) == 0 {
		return ""
	}
	split := make([][]string, len(panes))
	height := 0
	for i, pane := range panes {
		split[i] = strings.Split(pane, "\n")
		if len(split[i]) > height {
			height = len(split[i])
		}
	}
	var out strings.Builder
	for row := 0; row < height; row++ {
		for i, lines := range split {
			if i > 0 {
				out.WriteString(" ")
			}
			if row < len(lines) {
				out.WriteString(lines[row])
			}
		}
		if row < height-1 {
			out.WriteString("\n")
		}
	}
	return out.String()
}

func (m *Model) renderSidebar(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	lines := make([]string, 0, innerH)

	names := m.playlists.Names()
	allActive := m.view == viewAll
	allSelected := m.focus == focusSidebar && m.sidebarCursor == 0
	lines = append(lines, sidebarRow("All tracks", fmt.Sprintf("%d", len(m.tracks)), allActive, allSelected, false, innerW))

	favCount := len(m.favoriteTracks())
	recentCount := len(m.recentTracks(50))
	lines = append(lines, sidebarRow(iconFavorite+" Favorites", fmt.Sprintf("%d", favCount),
		m.view == viewFavorites, m.focus == focusSidebar && m.sidebarCursor == 1, false, innerW))
	lines = append(lines, sidebarRow("Recent", fmt.Sprintf("%d", recentCount),
		m.view == viewRecent, m.focus == focusSidebar && m.sidebarCursor == 2, false, innerW))
	lines = append(lines, "")
	lines = append(lines, sectionStyle.Render(truncateText(fmt.Sprintf("PLAYLISTS  %d", len(names)), innerW)))

	rows := m.sidebarRows()
	if len(names) == 0 {
		lines = append(lines, dimStyle.Render(truncateText("No playlists", innerW)))
		lines = append(lines, dimStyle.Render(truncateText("P: create", innerW)))
	} else {
		start := m.sidebarOffset
		if start > len(names) {
			start = len(names)
		}
		end := minInt(len(names), start+rows)
		for i := start; i < end; i++ {
			name := names[i]
			count := 0
			if pl, ok := m.playlists.Get(name); ok {
				count = len(pl.Tracks)
			}
			active := strings.EqualFold(m.view, name)
			selected := m.focus == focusSidebar && m.sidebarCursor == i+3
			drop := m.dragActive && strings.EqualFold(m.dragTarget, name)
			lines = append(lines, playlistSidebarLines(innerW, name, count, active, selected, drop)...)
		}
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	borderColor, titleColor := m.sidebarPaneColors()
	return renderBox("Library", lines, width, height, borderColor, titleColor)
}

func sidebarRow(label, count string, active, selected, drop bool, width int) string {
	mark := " "
	if drop {
		mark = currentGlyphs.Drop
	} else if active {
		mark = currentGlyphs.Active
	} else if selected {
		mark = currentGlyphs.Cursor
	}
	left := mark + " " + label
	plain := padBetween(left, count, width)
	switch {
	case drop:
		return dropStyle.Render(plain)
	case selected:
		return selectedStyle.Render(plain)
	case active:
		return playingStyle.Render(plain)
	default:
		return textStyle.Render(plain)
	}
}

// playlistSidebarLines renders one playlist as two rows: the name and a dim
// "N tracks" caption. The taller row pair is much easier to hit with a mouse
// and keeps long names from being squeezed next to the counter.
func playlistSidebarLines(width int, name string, count int, active, selected, drop bool) []string {
	mark := " "
	switch {
	case drop:
		mark = currentGlyphs.Drop
	case active:
		mark = currentGlyphs.Active
	case selected:
		mark = currentGlyphs.Cursor
	}
	name = cleanText(name)
	head := mark + " " + currentGlyphs.Playlist + " " + truncateText(name, maxInt(1, width-4))
	caption := "    " + trackCount(count)
	headLine := fitLine(head, width)
	captionLine := fitLine(caption, width)
	switch {
	case drop:
		return []string{dropStyle.Render(headLine), dropStyle.Render(captionLine)}
	case selected:
		return []string{selectedStyle.Render(headLine), selectedStyle.Render(captionLine)}
	case active:
		return []string{playingStyle.Render(headLine), dimStyle.Render(captionLine)}
	default:
		return []string{textStyle.Render(headLine), faintStyle.Render(captionLine)}
	}
}

func (m *Model) renderCenter(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	lines := make([]string, 0, innerH)

	if m.searching {
		input := m.searchInput.View()
		if ansi.StringWidth(input) > innerW {
			input = ansi.Truncate(input, innerW, ellipsisFor(innerW))
		}
		lines = append(lines, input)
	}

	if hdr := m.trackListHeader(innerW); hdr != "" {
		lines = append(lines, hdr)
	}
	rows := m.listRows()
	listLines := m.renderTrackRows(innerW, rows)
	lines = append(lines, listLines...)

	if len(lines) > innerH-1 {
		lines = lines[:maxInt(0, innerH-1)]
	}
	for len(lines) < innerH-1 {
		lines = append(lines, "")
	}

	footerLeft := fmt.Sprintf("%d tracks", len(m.visible))
	if m.search != "" || m.filterKind != "" {
		footerLeft = fmt.Sprintf("%d of %d tracks", len(m.visible), len(m.baseTracks()))
	}
	footerRight := ""
	if m.selectionCount() > 0 {
		footerLeft = fmt.Sprintf("%d selected of %d", m.selectionCount(), len(m.visible))
		footerRight = "x add" + currentGlyphs.Separator + "D delete"
	} else if m.current != nil && len(m.queue) > 0 {
		footerRight = fmt.Sprintf("queue %d/%d", m.queueIndex+1, len(m.queue))
	} else if len(m.visible) > 0 {
		footerRight = "enter to play"
	}
	lines = append(lines, dimStyle.Render(padBetween("  "+footerLeft, footerRight+"  ", innerW)))

	title := m.viewLabel()
	if label := m.filterLabel(); label != "" {
		title += currentGlyphs.Separator + truncateText(cleanText(label), 30)
	}
	if m.search != "" {
		title += currentGlyphs.Separator + "/" + truncateText(cleanText(m.search), 24)
	}
	borderColor, titleColor := m.tracksPaneColors()
	return renderBox(title, lines, width, height, borderColor, titleColor)
}

// trackColumns are the fixed-width parts of a track row; the title takes the
// rest. Columns disappear as the window narrows.
type trackColumns struct {
	number int
	artist int
	dur    int
}

func trackLayout(width int) trackColumns {
	switch {
	case width >= 80:
		return trackColumns{number: 3, artist: 18, dur: 6}
	case width >= 62:
		return trackColumns{number: 3, artist: 14, dur: 6}
	case width >= 44:
		return trackColumns{number: 3, dur: 6}
	default:
		return trackColumns{dur: 5}
	}
}

func padCell(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncateText(s, w)
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

func padCellLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncateText(s, w)
	return strings.Repeat(" ", w-ansi.StringWidth(s)) + s
}

// trackHeaderRows is the height of the column header row above the track list.
func trackHeaderRows(innerW int) int {
	if innerW < 44 {
		return 0
	}
	return 1
}

// trackHeaderCols are the fixed columns of the current list mode.
func (m *Model) trackHeaderCols(width int) trackColumns {
	if m.twoLineTracks() {
		// The artist moved to its own line under the title.
		return trackColumns{number: 3, dur: 6}
	}
	return trackLayout(width)
}

// trackListHeader is the column header row shown above the track list.
func (m *Model) trackListHeader(width int) string {
	if trackHeaderRows(width) == 0 {
		return ""
	}
	cols := m.trackHeaderCols(width)
	prefix := "    "
	if cols.number > 0 {
		prefix += padCellLeft("#", cols.number) + " "
	}
	tail := ""
	if cols.artist > 0 {
		tail += " " + padCell("ARTIST", cols.artist)
	}
	tail += " " + padCellLeft("TIME", cols.dur)
	titleW := width - ansi.StringWidth(prefix) - ansi.StringWidth(tail)
	if titleW < 6 {
		return ""
	}
	return faintStyle.Render(prefix + padCell("TITLE", titleW) + tail)
}

// trackCell is one rendered line of a track row.
type trackCell struct {
	text   string
	artist bool
}

// trackMarkers are the three cell-wide markers at the start of a track row.
func (m *Model) trackMarkers(i int, t model.Track) (cursor, bar, fav string) {
	cursor = " "
	if i == m.cursor {
		cursor = currentGlyphs.Cursor
	} else if m.isSelected(t.Path) {
		cursor = currentGlyphs.Checked
	}
	bar = " "
	if m.current != nil && trackKey(m.current.Path) == trackKey(t.Path) {
		bar = "▌"
		if !currentGlyphs.SpectrumBlocks {
			bar = "|"
		}
	}
	fav = " "
	if m.stats != nil && m.stats.IsFavorite(t.Path) {
		fav = iconFavorite
	}
	return cursor, bar, fav
}

func (m *Model) renderTrackRows(width, rows int) []string {
	out := make([]string, 0, rows*m.trackRowHeight())
	if len(m.visible) == 0 {
		message := []string{}
		switch {
		case m.search != "":
			message = []string{
				"No tracks match " + truncateText("\""+cleanText(m.search)+"\"", maxInt(10, width-16)),
				"Press esc to clear the search.",
			}
		case m.filterKind != "":
			message = []string{
				"No tracks with this " + m.filterKind + ".",
				"Press A to cycle the filter" + currentGlyphs.Separator + "esc to clear it.",
			}
		case m.view == viewFavorites:
			message = []string{
				"No favorites yet.",
				"Select a track and press f to add it here.",
			}
		case m.view == viewRecent:
			message = []string{
				"Nothing played yet.",
				"Start a track and it will appear here.",
			}
		case m.view != viewAll:
			message = []string{
				"This playlist is empty.",
				"Open All tracks, select a track and press x.",
			}
		default:
			message = []string{
				"Your library is empty.",
				"Press a to search for a track or paste a link.",
			}
		}
		height := rows * m.trackRowHeight()
		top := maxInt(0, (height-len(message)-2)/2)
		for i := 0; i < top; i++ {
			out = append(out, "")
		}
		out = append(out, centerLine(accentStyle.Render(iconLogo), width))
		out = append(out, "")
		for _, line := range message {
			out = append(out, centerLine(dimStyle.Render(truncateText(line, width)), width))
		}
		for len(out) < height {
			out = append(out, "")
		}
		return out[:height]
	}

	end := minInt(len(m.visible), m.listOffset+rows)
	for i := m.listOffset; i < end; i++ {
		cells, playing := m.trackLines(i, width)
		selected := i == m.cursor || m.isSelected(m.visible[i].Path)
		for _, cell := range cells {
			switch {
			case selected:
				out = append(out, selectedStyle.Render(cell.text))
			case cell.artist && playing:
				out = append(out, dimStyle.Render(cell.text))
			case cell.artist:
				out = append(out, faintStyle.Render(cell.text))
			case playing:
				out = append(out, playingStyle.Render(cell.text))
			default:
				out = append(out, textStyle.Render(cell.text))
			}
		}
	}
	for len(out) < rows*m.trackRowHeight() {
		out = append(out, "")
	}
	return out
}

// trackLines renders one track: a single line on narrow windows, or the title
// with the artist underneath, like the player bar.
func (m *Model) trackLines(i, width int) ([]trackCell, bool) {
	t := m.visible[i]
	cursor, bar, fav := m.trackMarkers(i, t)
	playing := m.current != nil && trackKey(m.current.Path) == trackKey(t.Path)
	if !m.twoLineTracks() {
		return []trackCell{{text: m.trackRowText(i, t, cursor, bar, fav, width)}}, playing
	}
	cols := m.trackHeaderCols(width)
	prefix := cursor + bar + fav + " "
	if cols.number > 0 {
		prefix += padCellLeft(strconv.Itoa(i+1), cols.number) + " "
	}
	tail := " " + padCellLeft(model.FormatDuration(t.Duration), cols.dur)
	titleW := width - ansi.StringWidth(prefix) - ansi.StringWidth(tail)
	if titleW < 6 {
		titleW = 6
	}
	titleLine := prefix + padCell(cleanText(t.DisplayTitle()), titleW) + tail
	indent := strings.Repeat(" ", ansi.StringWidth(prefix))
	artistLine := fitLine(indent+padCell(cleanText(t.DisplayArtist()), maxInt(1, width-ansi.StringWidth(prefix))), width)
	return []trackCell{{text: titleLine}, {text: artistLine, artist: true}}, playing
}

// trackRowText is the single-line track row used on narrow windows: the artist
// is appended to the title, and the fixed columns appear when there is room.
func (m *Model) trackRowText(i int, t model.Track, cursor, bar, fav string, width int) string {
	cols := trackLayout(width)
	line := cursor + bar + fav + " "
	if cols.number > 0 {
		line += padCellLeft(strconv.Itoa(i+1), cols.number) + " "
	}
	title := cleanText(t.DisplayTitle())
	if cols.artist == 0 {
		if artist := cleanText(t.DisplayArtist()); artist != "" {
			title += currentGlyphs.Separator + artist
		}
	}
	tail := ""
	if cols.artist > 0 {
		tail += " " + padCell(cleanText(t.DisplayArtist()), cols.artist)
	}
	tail += " " + padCellLeft(model.FormatDuration(t.Duration), cols.dur)
	titleW := width - ansi.StringWidth(line) - ansi.StringWidth(tail)
	if titleW < 6 {
		titleW = 6
	}
	line += padCell(title, titleW) + tail
	return fitLine(line, width)
}

// renderNowPlayingPane draws the cover, the track block and the spectrum. The
// main screen puts it in the right column and the full-screen cover puts the
// very same pane on the left, so the two stay one-to-one.
func (m *Model) renderNowPlayingPane(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	lines := make([]string, 0, innerH)

	artW, artH := m.rightArtSize(innerW, innerH)

	if artH > 0 {
		img := m.artImage
		if img == nil {
			img = placeholderImage(artW, artH*2)
		}
		artLines := renderArt(img, artW, artH)
		pad := maxInt(0, (innerW-artW)/2)
		for _, line := range artLines {
			lines = append(lines, fitLine(strings.Repeat(" ", pad)+line, innerW))
		}
		lines = append(lines, "")
	}

	if m.current == nil {
		lines = append(lines, centerLine(titleStyle.Render("Nothing playing"), innerW))
		lines = append(lines, centerLine(dimStyle.Render("Select a track and press enter"), innerW))
	} else {
		titleLines := wrapText(cleanText(m.current.DisplayTitle()), innerW, 2)
		for _, line := range titleLines {
			lines = append(lines, titleStyle.Render(line))
		}
		lines = append(lines, accent2Style.Render(truncateText(cleanText(m.current.DisplayArtist()), innerW)))
		album := cleanText(m.current.DisplayAlbum())
		if y := strings.TrimSpace(cleanText(m.current.Year)); y != "" {
			album += currentGlyphs.Separator + y
		}
		ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(m.current.Path), "."))
		if ext == "" {
			ext = "AUDIO"
		}
		ext = cleanText(ext)
		if strings.TrimSpace(album) != "" {
			album += currentGlyphs.Separator + ext
		} else {
			album = ext
		}
		lines = append(lines, dimStyle.Render(truncateText(album, innerW)))
		if m.artLoading {
			lines = append(lines, dimStyle.Render("loading cover"+currentGlyphs.Ellipsis))
		}
	}

	if innerH-len(lines) >= 3 {
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("SPECTRUM")+dimStyle.Render("  live FFT"))
		// Let the bars use all remaining height and stay glued to the bottom
		// of the pane instead of leaving a growing gap underneath.
		rows := innerH - len(lines)
		if rows > 0 {
			lines = append(lines, renderSpectrum(m.spectrum, innerW, rows)...)
		}
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return renderBox("Now playing "+iconCover+currentGlyphs.Separator+"c", lines, width, height, colFaint, colAccent2)
}

// renderRightPane is the main-screen entry point for the now-playing pane.
func (m *Model) renderRightPane(width, height int) string {
	return m.renderNowPlayingPane(width, height)
}

// rightArtSize returns the cover size that fits the now-playing pane.
func (m *Model) rightArtSize(innerW, innerH int) (artW, artH int) {
	artW = minInt(innerW, 40)
	artH = artW / 2
	if maxArt := innerH - 8; artH > maxArt {
		artH = maxArt
		artW = minInt(artW, artH*2)
	}
	if artH < 4 {
		return 0, 0
	}
	return artW, artH
}

type coverPane struct {
	left   int
	top    int
	width  int
	height int
}

type coverLayoutSpec struct {
	grid       bool
	nowPlaying coverPane
	visualizer coverPane
	upNext     coverPane
	art        coverPane
	bodyH      int
	playerH    int
	playerTop  int
}

// coverLayout computes the full-screen cover: the same Now playing pane as the
// main screen on the left, the ASCII visualizer in the middle, the UP NEXT
// queue on the right and the main Player box spanning the bottom. When the
// window is too small the visualizer and the queue are dropped and the
// now-playing pane takes the whole width.
func (m *Model) coverLayout(w, h int) coverLayoutSpec {
	var out coverLayoutSpec
	_, baseRight := paneWidths(w)
	out.playerH = playerHeightFor(w, h, baseRight)
	out.bodyH = h - 1 - out.playerH - 2
	if out.bodyH < 6 {
		out.bodyH = 6
	}
	out.playerTop = 1 + out.bodyH

	const gap = 1
	gridW := w - 2
	leftW := maxInt(baseRight, 30)
	rightW := maxInt(30, gridW*34/100)
	midW := gridW - leftW - rightW - gap*2
	if w < 88 || out.bodyH < 14 || midW < 26 {
		return out
	}

	out.grid = true
	x := (w - gridW) / 2
	out.nowPlaying = coverPane{left: x, top: 1, width: leftW, height: out.bodyH}
	out.visualizer = coverPane{left: x + leftW + gap, top: 1, width: midW, height: out.bodyH}
	out.upNext = coverPane{left: out.visualizer.left + midW + gap, top: 1, width: rightW, height: out.bodyH}
	out.art = m.nowPlayingArtPane(out.nowPlaying)
	return out
}

// nowPlayingArtPane returns the terminal rectangle the artwork occupies inside
// a now-playing pane, mirroring the placement used by renderNowPlayingPane.
func (m *Model) nowPlayingArtPane(pane coverPane) coverPane {
	innerW := pane.width - 4
	innerH := pane.height - 2
	artW, artH := m.rightArtSize(innerW, innerH)
	if artW <= 0 || artH <= 0 {
		return coverPane{}
	}
	pad := maxInt(0, (innerW-artW)/2)
	return coverPane{
		left:   pane.left + 2 + pad,
		top:    pane.top + 1,
		width:  artW,
		height: artH,
	}
}

func coverPaneContains(p coverPane, x, y int) bool {
	return x >= p.left && x < p.left+p.width && y >= p.top && y < p.top+p.height
}

// renderCover draws the full-screen cover. The now-playing pane and the player
// box are the very same widgets as on the main screen, the ASCII visualizer
// fills the space between them and the queue.
func (m *Model) renderCover(w, h int) string {
	layout := m.coverLayout(w, h)
	blank := strings.Repeat(" ", w)
	lines := []string{fitLine(m.renderHeader(w), w)}
	if layout.grid {
		left := strings.Split(m.renderNowPlayingPane(layout.nowPlaying.width, layout.nowPlaying.height), "\n")
		mid := strings.Split(m.renderVisualizer(layout.visualizer.width, layout.visualizer.height), "\n")
		right := strings.Split(m.renderCoverUpNextPane(layout.upNext), "\n")
		for i := 0; i < layout.bodyH; i++ {
			row := strings.Repeat(" ", layout.nowPlaying.left) + coverRowAt(left, i) + " " +
				coverRowAt(mid, i) + " " + coverRowAt(right, i)
			lines = append(lines, fitLine(row, w))
		}
	} else {
		pane := strings.Split(m.renderNowPlayingPane(w, layout.bodyH), "\n")
		for i := 0; i < layout.bodyH; i++ {
			lines = append(lines, fitLine(coverRowAt(pane, i), w))
		}
	}
	lines = append(lines, strings.Split(m.renderPlayer(w), "\n")...)
	lines = append(lines, fitLine(m.renderCoverHints(), w))
	lines = append(lines, m.renderToastLine(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, blank)
	}
	return strings.Join(lines, "\n")
}

// coverRowAt returns one row of an already rendered pane, tolerating panes that
// came out shorter than expected.
func coverRowAt(pane []string, i int) string {
	if i < 0 || i >= len(pane) {
		return ""
	}
	return pane[i]
}

func (m *Model) coverUpNextLimit(pane coverPane) int {
	// One row for the position header, one for the footer.
	return minInt(64, maxInt(0, pane.height-4))
}

func (m *Model) renderCoverUpNextPane(pane coverPane) string {
	innerW := pane.width - 4
	innerH := pane.height - 2
	if innerW < 1 || innerH < 1 {
		return renderBox("Up next", nil, pane.width, pane.height, colFaint, colAccent2)
	}
	lines := make([]string, 0, innerH)
	limit := m.coverUpNextLimit(pane)
	tracks := m.upNextTracks(limit)
	position := truncateText(m.coverQueueText(), innerW)
	header := fitLine(faintStyle.Render(position), innerW)
	if mouseHintAvailable() && len(tracks) > 0 && innerW >= 28 {
		header = padBetween(faintStyle.Render(position), faintStyle.Render("click to play"), innerW)
	}
	lines = append(lines, header)

	if len(tracks) == 0 {
		message := "Queue is empty"
		if m.current == nil {
			message = "Nothing playing"
		}
		lines = append(lines, fitLine(dimStyle.Render(message), innerW))
	} else {
		for i, track := range tracks {
			prefix := fmt.Sprintf("%2d. ", i+1)
			label := cleanText(track.DisplayTitle())
			if artist := strings.TrimSpace(cleanText(track.Artist)); artist != "" {
				label = artist + " " + currentGlyphs.Dash + " " + label
			}
			duration := ""
			if track.Duration > 0 {
				duration = model.FormatDuration(track.Duration)
			}
			avail := innerW - ansi.StringWidth(prefix) - ansi.StringWidth(duration)
			if duration != "" {
				avail--
			}
			label = truncateText(label, maxInt(0, avail))
			prefixStyle, labelStyle := dimStyle, textStyle
			if i == 0 {
				prefixStyle, labelStyle = accent2Style, accent2Style.Bold(true)
			}
			left := prefixStyle.Render(prefix) + labelStyle.Render(label)
			row := left
			if duration != "" {
				row = padBetween(left, faintStyle.Render(duration), innerW)
			} else {
				row = fitLine(row, innerW)
			}
			lines = append(lines, row)
		}
	}

	if footer := m.coverUpNextFooter(tracks, innerW); footer != "" {
		for len(lines) < innerH-1 {
			lines = append(lines, "")
		}
		lines = append(lines, footer)
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return renderBox("Up next", lines, pane.width, pane.height, colFaint, colAccent2)
}

// coverUpNextFooter reports whether the visible list was cut off and how many
// tracks remain, so the panel never looks like it simply stopped.
func (m *Model) coverUpNextFooter(tracks []model.Track, width int) string {
	if len(tracks) == 0 || width <= 0 {
		return ""
	}
	if m.repeat == "one" {
		return fitLine(faintStyle.Render("repeat one"), width)
	}
	all := m.upNextTracks(maxInt(1, len(m.queue)+1))
	hidden := len(all) - len(tracks)
	label := "End of queue"
	if hidden > 0 {
		label = fmt.Sprintf("+%d more", hidden)
	}
	if m.repeat == "all" && width >= 30 {
		return padBetween(faintStyle.Render(label), faintStyle.Render("repeat all"), width)
	}
	return fitLine(faintStyle.Render(label), width)
}

func (m *Model) coverUpNextTrackAt(pane coverPane, x, y int) (model.Track, bool) {
	if x < pane.left+1 || x >= pane.left+pane.width-1 ||
		y < pane.top+1 || y >= pane.top+pane.height-1 {
		return model.Track{}, false
	}
	row := y - (pane.top + 1)
	if row <= 0 {
		return model.Track{}, false
	}
	index := row - 1
	tracks := m.upNextTracks(m.coverUpNextLimit(pane))
	if index < 0 || index >= len(tracks) {
		return model.Track{}, false
	}
	return tracks[index], true
}

func (m *Model) coverQueueText() string {
	if m.current == nil {
		return ""
	}
	if len(m.queue) == 0 {
		return "queue empty"
	}
	if m.shuffle {
		pos := m.shufflePos
		if pos < 0 || pos >= len(m.shuffleOrder) || len(m.shuffleOrder) != len(m.queue) {
			pos = m.shufflePosition(m.queueIndex)
		}
		if pos >= 0 {
			return fmt.Sprintf("shuffle %d/%d", pos+1, len(m.shuffleOrder))
		}
	}
	pos := m.queueIndex
	if pos < 0 || pos >= len(m.queue) {
		pos = m.queueIndexFor(m.current.Path)
	}
	if pos >= 0 {
		return fmt.Sprintf("queue %d/%d", pos+1, len(m.queue))
	}
	return "queue"
}

// upNextTracks returns the tracks that will actually follow the current one.
// With shuffle enabled it follows the precomputed shuffle order, so the list
// matches playback instead of showing the raw queue.
func (m *Model) upNextTracks(limit int) []model.Track {
	if limit <= 0 || len(m.queue) == 0 || m.current == nil {
		return nil
	}
	if m.repeat == "one" {
		return []model.Track{*m.current}
	}
	byPath := make(map[string]model.Track, len(m.tracks))
	for _, track := range m.tracks {
		byPath[trackKey(track.Path)] = track
	}
	out := make([]model.Track, 0, limit)

	if m.shuffle {
		pos := m.ensureShuffleOrder()
		if pos < 0 {
			return nil
		}
		for offset := 1; offset < len(m.shuffleOrder) && len(out) < limit; offset++ {
			orderIndex := pos + offset
			if orderIndex >= len(m.shuffleOrder) {
				if m.repeat != "all" {
					break
				}
				orderIndex %= len(m.shuffleOrder)
				if orderIndex == pos {
					break
				}
			}
			queueIndex := m.shuffleOrder[orderIndex]
			if queueIndex < 0 || queueIndex >= len(m.queue) {
				continue
			}
			track, ok := byPath[trackKey(m.queue[queueIndex])]
			if !ok {
				continue
			}
			out = append(out, track)
		}
		return out
	}

	start := m.queueIndex
	if start < 0 || start >= len(m.queue) || trackKey(m.queue[start]) != trackKey(m.current.Path) {
		start = m.queueIndexFor(m.current.Path)
	}
	if start < 0 {
		return nil
	}
	for offset := 1; offset < len(m.queue) && len(out) < limit; offset++ {
		idx := start + offset
		if idx >= len(m.queue) {
			if m.repeat != "all" {
				break
			}
			idx %= len(m.queue)
			if idx == start {
				break
			}
		}
		track, ok := byPath[trackKey(m.queue[idx])]
		if !ok {
			continue
		}
		out = append(out, track)
	}
	return out
}

func (m *Model) renderCoverHints() string {
	w, _ := m.dims()
	if w >= 110 {
		return hintLine(
			keyHint("c / esc", "close"),
			keyHint("space", "pause"),
			keyHint(currentGlyphs.LeftRight, "seek"),
			keyHint("-/+", "volume"),
			keyHint("[ ]", "speed"),
			keyHint("v", "visualizer"),
			keyHint("Q", "EQ"),
			keyHint("t", "theme"),
			keyHint("?", "help"),
			keyHint("q", "quit"),
		)
	}
	if w >= 80 {
		return hintLine(
			keyHint("c / esc", "close"),
			keyHint("space", "pause"),
			keyHint(currentGlyphs.LeftRight, "seek"),
			keyHint("v", "visualizer"),
			keyHint("Q", "EQ"),
			keyHint("t", "theme"),
			keyHint("?", "help"),
		)
	}
	return hintLine(
		keyHint("c", "close"),
		keyHint("space", "pause"),
		keyHint("?", "help"),
	)
}

func (m *Model) renderPlayer(w int) string {
	innerW := maxInt(1, w-4)
	_, h := m.dims()
	_, rightW := paneWidths(w)
	lines := []string{
		m.playerTitleLine(innerW),
		m.playerArtistLine(innerW),
		m.playerProgressLine(innerW),
	}
	if rightW == 0 && w >= 54 && h >= 24 {
		specW := maxInt(8, innerW-4)
		spec := renderSpectrum(m.spectrum, specW, 1)
		line := dimStyle.Render("FFT ")
		if len(spec) > 0 {
			line += spec[0]
		}
		lines = append(lines, fitLine(line, innerW))
	}
	return renderBox("Player", lines, w, m.playerHeight(), colFaint, colAccent2)
}

func (m *Model) playerTitleLine(innerW int) string {
	return m.playerTitleLayout(innerW).line
}

type playerTitleLayout struct {
	line string

	shuffleStart, shuffleEnd int
	prevStart, prevEnd       int
	playStart, playEnd       int
	nextStart, nextEnd       int
	repeatStart, repeatEnd   int

	volBarStart, volBarEnd int
	volMinus, volPlus      int
}

func (m *Model) playerTitleLayout(innerW int) playerTitleLayout {
	var out playerTitleLayout
	out.volBarStart, out.volBarEnd = -1, -1
	out.volMinus, out.volPlus = -1, -1
	if innerW <= 0 {
		return out
	}

	shuffleIcon := iconShuffle
	shuffleStyle := dimStyle
	if m.shuffle {
		shuffleStyle = accent2Style.Bold(true)
	}
	repeatIcon := iconRepeat
	if m.repeat == "one" {
		repeatIcon = iconRepeat + " " + iconRepeatOne
	}
	repeatStyle := dimStyle
	if m.repeat != "off" {
		repeatStyle = accent2Style.Bold(true)
	}
	playing := m.current != nil && m.loaded && !m.paused && !m.ended
	playStyle := accent2Style.Bold(true)
	if m.current == nil {
		playStyle = faintStyle
	}
	// The play/pause glyph is a single text cell with no colored background.
	// Center the glyph itself; the repeat/shuffle controls can make the
	// surrounding group asymmetric.
	playIcon := iconPlayButton
	if playing {
		playIcon = iconPauseButton
	}
	playText := playStyle.Render(playIcon)

	prevIcon := iconPrev
	nextIcon := iconNext
	gap := 2
	shuffleW := ansi.StringWidth(shuffleIcon)
	prevW := ansi.StringWidth(prevIcon)
	playW := ansi.StringWidth(playText)
	nextW := ansi.StringWidth(nextIcon)
	// Reserve space for the gap and the "one" indicator in every mode so
	// cycling repeat does not shift the transport.
	repeatW := ansi.StringWidth(iconRepeat) + 1 + ansi.StringWidth(iconRepeatOne)
	transportW := prevW + gap + playW + gap + nextW
	if shuffleW > 0 {
		transportW += shuffleW + gap
	}
	if repeatW > 0 {
		transportW += gap + repeatW
	}

	// At extremely narrow widths keep the core transport usable.
	if transportW > innerW-2 {
		shuffleIcon, repeatIcon = "", ""
		shuffleW, repeatW = 0, 0
		transportW = prevW + gap + playW + gap + nextW
	}

	playStart := (innerW - playW) / 2
	if playStart < 0 {
		playStart = 0
	}
	playEnd := playStart + playW
	out.playStart = playStart
	out.playEnd = playEnd
	out.prevEnd = playStart - gap
	out.prevStart = out.prevEnd - prevW
	out.shuffleEnd = out.prevStart - gap
	out.shuffleStart = out.shuffleEnd - shuffleW
	out.nextStart = playEnd + gap
	out.nextEnd = out.nextStart + nextW
	out.repeatStart = out.nextEnd + gap
	out.repeatEnd = out.repeatStart + repeatW

	groupStart := out.shuffleStart
	if shuffleW == 0 {
		groupStart = out.prevStart
	}
	groupEnd := out.repeatEnd
	if repeatW == 0 {
		groupEnd = out.nextEnd
	}
	leftW := groupStart - 1
	if leftW < 0 {
		leftW = 0
	}
	rightStart := groupEnd + 1
	rightW := innerW - rightStart
	if rightW < 0 {
		rightW = 0
	}

	repeatText := ""
	if repeatW > 0 {
		repeatText = centerPad(repeatIcon, repeatW)
	}
	transport := ""
	if shuffleW > 0 {
		transport += shuffleStyle.Render(shuffleIcon) + strings.Repeat(" ", gap)
	}
	transport += keyStyle.Render(prevIcon) + strings.Repeat(" ", gap) +
		playText + strings.Repeat(" ", gap) + keyStyle.Render(nextIcon)
	if repeatW > 0 {
		transport += strings.Repeat(" ", gap) + repeatStyle.Render(repeatText)
	}

	volStr, barStart, barEnd := m.volumeGroup(rightW)
	volW := ansi.StringWidth(volStr)
	if volW > rightW {
		volStr = ansi.Truncate(volStr, rightW, "")
		volW = ansi.StringWidth(volStr)
	}
	volGroupStart := innerW - volW
	rightPart := strings.Repeat(" ", maxInt(0, rightW-volW)) + volStr
	if barStart >= 0 {
		out.volBarStart = volGroupStart + barStart
		out.volBarEnd = volGroupStart + barEnd
		out.volMinus = out.volBarStart - 1
		out.volPlus = out.volBarEnd
	}

	line := fitLineEllipsis(m.playerNowText(), leftW) + " " + transport + " " + rightPart
	out.line = fitLine(line, innerW)
	return out
}

func (m *Model) playerNowText() string {
	icon := currentGlyphs.Stop
	iconStyle := faintStyle
	text := dimStyle.Render("Nothing playing")
	if m.current != nil {
		if m.loaded && !m.paused && !m.ended {
			icon = iconPlay
		} else if m.paused || m.loaded {
			icon = iconPause
		}
		iconStyle = accent2Style
		text = titleStyle.Render(cleanText(m.current.DisplayTitle()))
	}
	speed := ""
	if m.speed != 1 {
		speed = accent2Style.Render(audio.SpeedLabel(m.speed)) + " "
	}
	return iconStyle.Render(icon) + " " + speed + text
}

func (m *Model) playerArtistLine(innerW int) string {
	if m.current == nil {
		return fitLineEllipsis("  "+dimStyle.Render("select a track and press enter"), innerW)
	}
	return fitLineEllipsis("  "+dimStyle.Render(cleanText(m.current.DisplayArtist())), innerW)
}

// volumeGroup returns the right-aligned volume widget and the bar offsets
// relative to the widget start. Negative offsets mean the compact widget has
// no interactive slider.
func (m *Model) volumeGroup(width int) (string, int, int) {
	if width < 4 {
		return "", -1, -1
	}
	if width >= 17 {
		barW := width - 11
		if barW > 30 {
			barW = 30
		}
		if barW >= 6 {
			volColor := colGreen
			if m.volume == 0 {
				volColor = colRed
			}
			bar := lipgloss.NewStyle().Foreground(volColor).Render(volumeBar(m.volume, barW))
			group := dimStyle.Render("vol ") + keyStyle.Render("-") + bar + keyStyle.Render("+") +
				dimStyle.Render(fmt.Sprintf(" %3d%%", m.volume))
			return group, 5, 5 + barW
		}
	}
	if width >= 8 {
		return dimStyle.Render("vol ") + textStyle.Render(fmt.Sprintf("%3d%%", m.volume)), -1, -1
	}
	pct := fmt.Sprintf("%d%%", m.volume)
	if width >= ansi.StringWidth(pct) {
		return textStyle.Render(pct), -1, -1
	}
	return "", -1, -1
}

func (m *Model) playerProgressLine(innerW int) string {
	start, segW := m.playerCenterSegment(innerW)
	return m.progressLine(innerW, start, segW, m.playerProgressRight(innerW, start+segW))
}

func (m *Model) playerProgressRight(innerW, segEnd int) string {
	space := innerW - segEnd
	if space < 6 {
		return ""
	}
	queue := ""
	if m.current != nil && len(m.queue) > 0 {
		queue = fmt.Sprintf("%d/%d", m.queueIndex+1, len(m.queue))
	}
	qW := ansi.StringWidth(queue)
	next := m.peekNextTitle()
	if next != "" {
		avail := space - 8 // "next  " plus two cells of breathing room
		if queue != "" {
			avail -= qW + 2
		}
		if avail >= 4 {
			right := dimStyle.Render("next  ") + textStyle.Render(ansi.Truncate(next, avail, ellipsisFor(avail)))
			if queue != "" {
				right += faintStyle.Render("  ") + dimStyle.Render(queue)
			}
			return right
		}
	}
	if queue != "" && space >= qW+1 {
		return dimStyle.Render(queue)
	}
	return ""
}

// coverProgressLine is used by the full-screen cover, where there is no player
// box and the bar can use the whole terminal width.
func (m *Model) progressLine(innerW, start, segW int, rightText string) string {
	pos := m.currentPosition()
	dur := m.duration
	progress := 0.0
	if dur > 0 {
		progress = float64(pos) / float64(dur)
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}

	leftLabel := model.FormatDuration(pos)
	rightLabel := model.FormatDuration(dur)
	if m.current == nil {
		leftLabel = "--:--"
		rightLabel = "--:--"
	}
	timeW := maxInt(7, ansi.StringWidth(rightLabel))
	var segment string
	if segW < timeW*2+3 {
		barW := maxInt(1, segW)
		segment = progressBar(progress, barW, m.current != nil && dur > 0)
	} else {
		barW := segW - timeW*2 - 2
		if barW < 1 {
			barW = 1
		}
		bar := progressBar(progress, barW, m.current != nil && dur > 0)
		left := dimStyle.Render(fmt.Sprintf("%-*s", timeW, leftLabel))
		right := dimStyle.Render(fmt.Sprintf("%*s", timeW, rightLabel))
		segment = left + " " + bar + " " + right
	}
	if ansi.StringWidth(segment) > segW {
		segment = truncateText(segment, segW)
	}
	if pad := segW - ansi.StringWidth(segment); pad > 0 {
		segment += strings.Repeat(" ", pad)
	}

	rightW := ansi.StringWidth(rightText)
	if rightText != "" && innerW-(start+segW) >= rightW+1 {
		gap := innerW - rightW - (start + segW)
		return strings.Repeat(" ", maxInt(0, start)) + segment + strings.Repeat(" ", gap) + rightText
	}
	return fitLine(strings.Repeat(" ", maxInt(0, start))+segment, innerW)
}

// playerCenterSegment returns a centered strip whose length matches the track
// list. Keeping the same width as the center pane makes the progress bar feel
// connected to the list, while centering it in the full player keeps the
// transport visually balanced against the wider now-playing pane.
func (m *Model) playerCenterSegment(innerW int) (start, width int) {
	_, _, _, _, _, centerW := m.layout()
	width = centerW - 4
	if width < 24 || width > innerW-4 {
		width = innerW - 8
	}
	if width < 8 {
		width = innerW
	}
	start = (innerW - width) / 2
	if start < 0 {
		start = 0
	}
	return
}

func (m *Model) peekNextTitle() string {
	if len(m.queue) == 0 {
		return ""
	}
	if m.shuffle {
		return "shuffle mode"
	}
	idx := m.queueIndex + 1
	if idx >= len(m.queue) {
		if m.repeat != "all" {
			return ""
		}
		idx = 0
	}
	if t, ok := m.findTrack(m.queue[idx]); ok {
		return cleanText(t.DisplayTitle())
	}
	return ""
}

func progressBar(progress float64, width int, enabled bool) string {
	if width <= 0 {
		return ""
	}
	if !enabled {
		return faintStyle.Render(strings.Repeat(currentGlyphs.ProgressEmpty, width))
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	filled := int(progress * float64(width))
	if filled > width {
		filled = width
	}
	if filled < width && progress > 0 {
		filled++
	}
	var b strings.Builder
	if filled > 0 {
		b.WriteString(accent2Style.Render(strings.Repeat(currentGlyphs.ProgressFull, filled)))
	}
	if filled < width {
		b.WriteString(faintStyle.Render(strings.Repeat(currentGlyphs.ProgressEmpty, width-filled)))
	}
	return b.String()
}

// playerContentX is the terminal column where the player box inner content
// starts (left border + one cell of padding).
const playerContentX = 2

// volumeBarBounds returns the terminal x range of the volume bar in the player
// title line. A negative range means the compact volume widget has no slider.
func (m *Model) volumeBarBounds(width int) (start, end int) {
	innerW := maxInt(1, width-4)
	layout := m.playerTitleLayout(innerW)
	if layout.volBarStart < 0 {
		return -1, -1
	}
	return playerContentX + layout.volBarStart, playerContentX + layout.volBarEnd
}

// playerProgressGeometry returns the terminal x range of the seek bar.
func (m *Model) playerProgressGeometry(width int) (start, barWidth int) {
	innerW := maxInt(1, width-4)
	segStart, segW := m.playerCenterSegment(innerW)
	rightLabel := model.FormatDuration(m.duration)
	timeW := maxInt(7, ansi.StringWidth(rightLabel))
	if segW < timeW*2+3 {
		return playerContentX + segStart, maxInt(1, segW)
	}
	barWidth = segW - timeW*2 - 2
	if barWidth < 1 {
		barWidth = 1
	}
	return playerContentX + segStart + timeW + 1, barWidth
}

const volumeSteps = 7

func volumeBar(volume, width int) string {
	if width <= 0 {
		return ""
	}
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	// Work in eighths of a cell so the slider looks continuous even though the
	// mouse resolves whole cells.
	units := volume * width
	full := units / 100
	partial := (units % 100) * (volumeSteps + 1) / 100
	var b strings.Builder
	b.WriteString(strings.Repeat(currentGlyphs.VolumeFull, full))
	empty := width - full
	if empty > 0 && partial > 0 && len(currentGlyphs.VolumePartial) > 0 {
		idx := partial - 1
		if idx >= len(currentGlyphs.VolumePartial) {
			idx = len(currentGlyphs.VolumePartial) - 1
		}
		b.WriteRune(currentGlyphs.VolumePartial[idx])
		empty--
	}
	b.WriteString(strings.Repeat(currentGlyphs.VolumeEmpty, empty))
	return b.String()
}

func (m *Model) renderHints() string {
	w, _ := m.dims()
	if m.searching {
		return hintLine(
			keyHint("type", "filter"),
			keyHint(currentGlyphs.UpDown, "select"),
			keyHint("enter", "play"),
			keyHint("esc", "clear"),
		)
	}
	if m.selectionCount() > 0 {
		if w >= 96 && mouseHintAvailable() {
			return hintLine(
				keyHint("ctrl+click", "toggle"),
				keyHint("drag", "to playlist"),
				keyHint("x", "add"),
				keyHint("D", "delete"),
				keyHint("esc", "clear"),
			)
		}
		return hintLine(
			keyHint("x", "add"),
			keyHint("D", "delete"),
			keyHint("esc", "clear"),
		)
	}
	if m.focus == focusSidebar {
		if w >= 96 {
			return hintLine(
				keyHint(currentGlyphs.UpDown, "playlists"),
				keyHint("enter", "open"),
				keyHint("tab", "tracks"),
				keyHint("P", "new"),
				keyHint("R", "rename"),
				keyHint("D", "delete"),
				keyHint("a", "search / add"),
				keyHint("?", "help"),
				keyHint("q", "quit"),
			)
		}
		if w >= 72 {
			return hintLine(
				keyHint(currentGlyphs.UpDown, "move"),
				keyHint("enter", "open"),
				keyHint("tab", "tracks"),
				keyHint("P", "new"),
				keyHint("?", "help"),
				keyHint("q", "quit"),
			)
		}
		return hintLine(
			keyHint(currentGlyphs.UpDown, "move"),
			keyHint("enter", "open"),
			keyHint("tab", "tracks"),
			keyHint("?", "help"),
		)
	}
	if w >= 104 {
		return hintLine(
			keyHint("enter", "play"),
			keyHint("space", "pause"),
			keyHint("/", "search"),
			keyHint("a", "search / add"),
			keyHint("P", "playlist"),
			keyHint("x", "add"),
			keyHint("d", "downloads"),
			keyHint("?", "help"),
			keyHint("q", "quit"),
		)
	}
	if w >= 80 {
		return hintLine(
			keyHint("enter", "play"),
			keyHint("space", "pause"),
			keyHint("/", "search"),
			keyHint("a", "add"),
			keyHint("d", "downloads"),
			keyHint("?", "help"),
		)
	}
	return hintLine(
		keyHint("enter", "play"),
		keyHint("space", "pause"),
		keyHint("/", "search"),
		keyHint("?", "help"),
	)
}

func (m *Model) renderToastLine(w int) string {
	if m.toast == "" {
		if m.startupNote != "" && time.Now().Before(m.startupUntil) {
			return renderToast(m.startupNote, toastInfo, w)
		}
		return strings.Repeat(" ", w)
	}
	return renderToast(m.toast, m.toastKind, w)
}

func (m *Model) viewWithModal(w, h int) string {
	_, _, contentH, _, _, _ := m.layout()
	header := m.renderHeader(w)
	modal := m.renderModal(w, contentH)
	content := placeBlock(modal, w, contentH)
	player := m.renderPlayer(w)
	hints := fitLine(m.renderModalHints(w), w)
	toast := m.renderToastLine(w)
	return strings.Join([]string{header, content, player, hints, toast}, "\n")
}

func (m *Model) renderModalHints(w int) string {
	switch m.modal {
	case modalAddLink:
		if len(m.linkResults) > 0 {
			return hintLine(
				keyHint("space", "preview"),
				keyHint("ctrl+space / x", "select"),
				keyHint("enter", "download"),
				keyHint("tab", "source"),
				keyHint("esc", "back"),
			)
		}
		if m.linkLoading {
			return hintLine(
				keyHint("tab", "source"),
				keyHint("esc", "cancel"),
			)
		}
		return hintLine(
			keyHint("enter", "search / confirm"),
			keyHint("tab", "source"),
			keyHint("ctrl+v", "paste"),
			keyHint("esc", "close"),
		)
	case modalNewPlaylist:
		return hintLine(
			keyHint("enter", "confirm"),
			keyHint("esc", "cancel"),
			keyHint("ctrl+v", "paste"),
		)
	case modalPreview:
		return hintLine(
			keyHint("enter", "queue all"),
			keyHint("esc", "cancel"),
		)
	case modalEQ:
		return hintLine(
			keyHint(currentGlyphs.LeftRight, "band"),
			keyHint(currentGlyphs.UpDown, "gain"),
			keyHint("0", "reset"),
			keyHint("1-4", "presets"),
			keyHint("-/+", "preamp"),
			keyHint("esc", "close"),
		)
	case modalImportM3U, modalExportM3U:
		return hintLine(
			keyHint("enter", "confirm"),
			keyHint("esc", "cancel"),
			keyHint("ctrl+v", "paste"),
		)
	case modalAddToPlaylist:
		return hintLine(
			keyHint(currentGlyphs.UpDown, "choose"),
			keyHint("enter", "add"),
			keyHint("esc", "cancel"),
		)
	case modalConfirmRemoveFromPlaylist:
		return hintLine(
			keyHint("y / enter", "remove"),
			keyHint("d", "delete from disk"),
			keyHint("esc", "cancel"),
		)
	case modalConfirmDeleteTrack, modalConfirmDeletePlaylist:
		return hintLine(
			keyHint("y / enter", "delete"),
			keyHint("esc", "cancel"),
		)
	case modalDownloads:
		if w < 80 {
			return hintLine(
				keyHint(currentGlyphs.UpDown, "select"),
				keyHint("r", "retry"),
				keyHint("c", "cancel"),
				keyHint("C", "clear"),
				keyHint("esc", "close"),
			)
		}
		return hintLine(
			keyHint(currentGlyphs.UpDown, "select"),
			keyHint("r/R", "retry"),
			keyHint("c", "cancel"),
			keyHint("C", "clear finished"),
			keyHint("a", "search / add"),
			keyHint("esc", "close"),
		)
	case modalHelp:
		return hintLine(
			keyHint(currentGlyphs.UpDown, "scroll"),
			keyHint("esc", "close"),
			keyHint("?", "close"),
		)
	case modalEditTags:
		return hintLine(
			keyHint("ctrl+s", "save"),
			keyHint("tab", "next field"),
			keyHint("esc", "cancel"),
		)
	case modalDuplicates:
		return hintLine(
			keyHint(currentGlyphs.UpDown, "keeper"),
			keyHint("n / p", "group"),
			keyHint("enter", "merge"),
			keyHint("esc", "close"),
		)
	case modalThemes:
		return hintLine(
			keyHint(currentGlyphs.UpDown, "preview"),
			keyHint("enter", "apply"),
			keyHint("esc", "cancel"),
		)
	case modalUpdate:
		switch m.updatePhase {
		case "", "error":
			return hintLine(
				keyHint("enter", "update"),
				keyHint("esc", "later"),
			)
		default:
			return dimStyle.Render("Please wait: the player will restart after the update.")
		}
	}
	return ""
}

func (m *Model) renderLoading(w, h int) string {
	frames := currentGlyphs.Spinner
	if len(frames) == 0 {
		frames = []rune("|/-\\")
	}
	frame := frames[m.spinner%len(frames)]

	logo := gradientText(iconLogo+" xngxltuiplayer", colAccent, colAccent2)
	var body string
	if m.loadErr != nil {
		body = logo + "\n\n" +
			errorStyle.Render("Could not load the library") + "\n\n" +
			dimStyle.Render(truncateText(cleanText(m.loadErr.Error()), maxInt(20, w-12))) + "\n\n" +
			hintLine(keyHint("r", "retry"), keyHint("q", "quit"))
	} else {
		body = logo + "\n\n" +
			accent2Style.Render(string(frame)) + "  " + textStyle.Render("Scanning your library"+currentGlyphs.Ellipsis) + "\n\n" +
			dimStyle.Render(truncateText(cleanText(m.cfg.MusicDir), maxInt(20, w-12))) + "\n" +
			dimStyle.Render("The first scan may take a moment.")
	}
	return placeBlock(body, w, h)
}

func (m *Model) renderTooSmall(w, h int) string {
	body := gradientText(iconLogo+" xngxltuiplayer", colAccent, colAccent2) + "\n\n" +
		textStyle.Render("Terminal too small") + "\n" +
		dimStyle.Render(fmt.Sprintf("%dx%d - need at least 54x16", w, h))
	return placeBlock(body, w, h)
}

// fitLineEllipsis pads a line to width and uses an ellipsis when it has to cut
// styled text.
func centerPad(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := ansi.StringWidth(s)
	if w >= width {
		return ansi.Truncate(s, width, "")
	}
	left := (width - w) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", width-w-left)
}

func fitLineEllipsis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) > width {
		s = ansi.Truncate(s, width, ellipsisFor(width))
	}
	if gap := width - ansi.StringWidth(s); gap > 0 {
		s += strings.Repeat(" ", gap)
	}
	return s
}

func padBetween(left, right string, width int) string {
	lw := ansi.StringWidth(left)
	rw := ansi.StringWidth(right)
	if lw+rw+1 > width {
		if rw >= width {
			return truncateText(right, width)
		}
		left = truncateText(left, width-rw-1)
		lw = ansi.StringWidth(left)
	}
	gap := width - lw - rw
	if gap < 0 {
		gap = 0
	}
	return left + strings.Repeat(" ", gap) + right
}

func placeBlock(block string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(block, "\n")
	out := make([]string, height)
	for i := range out {
		out[i] = strings.Repeat(" ", width)
	}
	top := (height - len(lines)) / 2
	if top < 0 {
		top = 0
	}
	for i, line := range lines {
		row := top + i
		if row >= height {
			break
		}
		w := ansi.StringWidth(line)
		left := (width - w) / 2
		if left < 0 {
			left = 0
		}
		out[row] = fitLine(strings.Repeat(" ", left)+line, width)
	}
	return strings.Join(out, "\n")
}

// sanitizeFrame is the last line of defence before Bubble Tea writes to the
// terminal. It keeps ANSI styles, converts invalid UTF-8, replaces tabs and
// other control characters, clips every line to the terminal width and makes
// sure the frame has exactly the expected number of rows. A broken badge or
// error message can therefore never wrap the whole UI.
func sanitizeFrame(view string, width, height int) string {
	if width <= 0 || height <= 0 {
		return view
	}
	lines := strings.Split(view, "\n")
	out := make([]string, height)
	for i := range out {
		line := ""
		if i < len(lines) {
			line = sanitizeANSIText(lines[i])
		}
		line = ansi.Truncate(line, width, "")
		if gap := width - ansi.StringWidth(line); gap > 0 {
			line += strings.Repeat(" ", gap)
		}
		out[i] = line
	}
	return strings.Join(out, "\n")
}

// sanitizeANSIText removes control characters while preserving CSI/OSC escape
// sequences used by lipgloss for colours and backgrounds.
func sanitizeANSIText(s string) string {
	s = strings.ToValidUTF8(s, "?")
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0x1b {
			start := i
			i++
			switch {
			case i < len(s) && s[i] == '[':
				i++
				for i < len(s) && s[i] >= 0x20 && s[i] <= 0x3f {
					i++
				}
				if i < len(s) && s[i] >= 0x40 && s[i] <= 0x7e {
					i++
				}
			case i < len(s) && s[i] == ']':
				i++
				for i < len(s) {
					if s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			case i < len(s):
				i++
			}
			b.WriteString(s[start:i])
			continue
		}
		if c < 0x20 || c == 0x7f {
			if c == '\t' || c == '\r' {
				b.WriteByte(' ')
			}
			i++
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}
