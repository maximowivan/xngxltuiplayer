package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// handleMouse maps terminal clicks and wheel events to the visible widgets.
func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.loading || m.loadErr != nil {
		return m, nil
	}
	if m.modal != modalNone {
		return m.handleModalMouse(msg)
	}
	w, h := m.dims()
	if w < 54 || h < 16 {
		return m, nil
	}

	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		return m.handleWheel(msg)
	}
	if msg.Action == tea.MouseActionMotion {
		return m.handleMouseMotion(msg)
	}
	if msg.Action == tea.MouseActionRelease {
		return m.handleMouseRelease(msg)
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	m.resetDrag()
	if m.coverMode {
		return m.handleCoverClick(msg)
	}

	_, _, contentH, sidebarW, rightW, centerW := m.layout()
	contentTop := 1
	playerTop := contentTop + contentH
	playerInnerTop := playerTop + 1
	if msg.Y == playerInnerTop {
		return m, m.clickPlayerTitle(msg.X, w)
	}
	if msg.Y == playerInnerTop+2 {
		m.seekFromProgressBar(msg.X, w)
		return m, nil
	}
	if msg.Y < contentTop || msg.Y >= contentTop+contentH {
		return m, nil
	}
	innerTop := contentTop + 1
	centerX := 0
	if sidebarW > 0 {
		centerX = sidebarW + 1
	}
	rightX := centerX + centerW + 1

	switch {
	case sidebarW > 0 && msg.X < sidebarW:
		m.clickSidebar(msg.Y - innerTop)
		return m, nil

	case msg.X >= centerX && msg.X < centerX+centerW:
		return m.clickTracks(msg.Y-innerTop, msg.X, centerX, centerW, msg.Ctrl)

	case rightW > 0 && msg.X >= rightX && msg.X < rightX+rightW:
		m.clickNowPlaying(msg.X-rightX, msg.Y-innerTop, rightW, contentH)
		return m, nil
	}
	return m, nil
}

func (m *Model) handleWheel(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.coverMode {
		return m, nil
	}
	up := msg.Button == tea.MouseButtonWheelUp
	step := 3
	sign := 1
	if up {
		step = -3
		sign = -1
	}

	_, _, contentH, sidebarW, _, centerW := m.layout()
	playerTop := 1 + contentH
	if msg.Y == playerTop+1 {
		// The player title line doubles as a volume slider.
		if up {
			m.setVolume(m.volume + 5)
		} else {
			m.setVolume(m.volume - 5)
		}
		return m, nil
	}
	if msg.Y < 1 || msg.Y >= 1+contentH {
		return m, nil
	}
	centerX := 0
	if sidebarW > 0 {
		centerX = sidebarW + 1
	}

	if sidebarW > 0 && msg.X < sidebarW {
		m.focus = focusSidebar
		m.moveSidebar(sign)
		return m, nil
	}
	if msg.X >= centerX && msg.X < centerX+centerW {
		m.focus = focusTracks
		m.moveCursor(step)
	}
	return m, nil
}

func (m *Model) clickSidebar(innerLine int) {
	innerH := m.contentH() - 2
	if innerLine < 0 || innerLine >= innerH {
		return
	}
	m.focus = focusSidebar
	switch {
	case innerLine == 0:
		m.sidebarCursor = 0
		m.view = viewAll
		m.rebuildVisible("")
		m.markDirty()
	case innerLine == 1:
		m.sidebarCursor = 1
		m.view = viewFavorites
		m.rebuildVisible("")
		m.markDirty()
	case innerLine == 2:
		m.sidebarCursor = 2
		m.view = viewRecent
		m.rebuildVisible("")
		m.markDirty()
	case innerLine >= 5:
		idx := m.sidebarOffset + (innerLine-5)/2
		names := m.playlists.Names()
		if idx >= 0 && idx < len(names) {
			m.sidebarCursor = idx + 3
			m.view = names[idx]
			m.rebuildVisible("")
			m.markDirty()
		}
	}
}

func (m *Model) clickTracks(innerLine, x, centerX, centerW int, ctrl bool) (tea.Model, tea.Cmd) {
	innerH := m.contentH() - 2
	if innerLine < 0 || innerLine >= innerH {
		return m, nil
	}
	if x < centerX+1 || x >= centerX+centerW-1 {
		return m, nil
	}

	searchOffset := 0
	if m.searching {
		searchOffset = 1
	}
	row := innerLine - searchOffset - trackHeaderRows(centerW-4)
	height := m.trackRowHeight()
	if row < 0 || row >= m.listRows()*height {
		return m, nil
	}
	idx := m.listOffset + row/height
	if idx < 0 || idx >= len(m.visible) {
		return m, nil
	}

	if m.searching {
		m.exitSearch(false)
	}
	m.focus = focusTracks
	path := m.visible[idx].Path

	if ctrl {
		m.cursor = idx
		m.clampListOffset()
		m.toggleSelected(path)
		m.lastClickValid = false
		return m, nil
	}
	if !m.isSelected(path) {
		m.clearSelection()
	}

	now := time.Now()
	doubleClick := m.lastClickValid &&
		m.lastClickRow == idx &&
		now.Sub(m.lastClickAt) <= 450*time.Millisecond

	m.cursor = idx
	m.clampListOffset()
	m.startDragCandidate(path, x, 2+innerLine)
	m.lastClickAt = now
	m.lastClickRow = idx
	m.lastClickValid = !doubleClick

	if doubleClick {
		m.lastClickValid = false
		return m, m.playSelected()
	}
	return m, nil
}

// clickNowPlaying opens the full-screen cover when the artwork is clicked.
func (m *Model) clickNowPlaying(innerX, innerY, width, contentH int) {
	innerW := width - 4
	innerH := contentH - 2
	artW, artH := m.rightArtSize(innerW, innerH)
	if artW <= 0 || artH <= 0 {
		return
	}
	pad := maxInt(0, (innerW-artW)/2)
	if innerY < 0 || innerY >= artH {
		return
	}
	if innerX < 2+pad || innerX >= 2+pad+artW {
		return
	}
	m.coverMode = true
}

// clickPlayerTitle maps a click on the player title row to the transport,
// shuffle/repeat and volume widgets. The full-screen cover shows the very same
// player box at the bottom, so both screens share this hit testing.
func (m *Model) clickPlayerTitle(x, width int) tea.Cmd {
	innerW := maxInt(1, width-4)
	col := x - playerContentX
	layout := m.playerTitleLayout(innerW)
	switch {
	case col >= 0 && col < ansi.StringWidth(iconPause) && m.current != nil:
		return m.togglePlay()
	case col >= layout.shuffleStart && col < layout.shuffleEnd:
		m.toggleShuffle()
	case col >= layout.prevStart && col < layout.prevEnd:
		return m.prevTrack()
	case col >= layout.playStart-1 && col < layout.playEnd+1:
		return m.togglePlay()
	case col >= layout.nextStart && col < layout.nextEnd:
		return m.nextTrack()
	case col >= layout.repeatStart && col < layout.repeatEnd:
		m.cycleRepeat()
	case layout.volBarStart >= 0 && col >= layout.volBarStart && col < layout.volBarEnd:
		m.volDragging = true
		m.setVolumeFromX(x, width)
	case layout.volMinus >= 0 && col == layout.volMinus:
		m.setVolume(m.volume - 5)
	case layout.volPlus >= 0 && col == layout.volPlus:
		m.setVolume(m.volume + 5)
	}
	return nil
}

// handleCoverClick routes clicks in the full-screen cover: the visualizer
// cycles its variants, the artwork closes the mode, the queue starts a track
// and the player box at the bottom behaves exactly like the main screen one.
func (m *Model) handleCoverClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	w, h := m.dims()
	layout := m.coverLayout(w, h)
	if layout.grid {
		if coverPaneContains(layout.visualizer, msg.X, msg.Y) {
			m.cycleCoverAnim(1)
			return m, nil
		}
		if layout.art.width > 0 && coverPaneContains(layout.art, msg.X, msg.Y) {
			m.coverMode = false
			return m, nil
		}
		if track, ok := m.coverUpNextTrackAt(layout.upNext, msg.X, msg.Y); ok {
			if idx := m.queueIndexFor(track.Path); idx >= 0 {
				return m, m.playQueueIndex(idx)
			}
			return m, nil
		}
	} else if art := m.nowPlayingArtPane(coverPane{top: 1, width: w, height: layout.bodyH}); art.width > 0 &&
		coverPaneContains(art, msg.X, msg.Y) {
		m.coverMode = false
		return m, nil
	}

	switch msg.Y {
	case layout.playerTop + 1:
		return m, m.clickPlayerTitle(msg.X, w)
	case layout.playerTop + 3:
		m.seekFromProgressBar(msg.X, w)
	}
	return m, nil
}

func (m *Model) seekFromProgressBar(x, width int) {
	if m.current == nil || m.duration <= 0 {
		return
	}
	start, barWidth := m.playerProgressGeometry(width)
	if barWidth <= 0 || x < start || x >= start+barWidth {
		return
	}
	frac := float64(x-start) / float64(barWidth)
	m.seekTo(time.Duration(float64(m.duration) * frac))
}

func (m *Model) setVolumeFromX(x, width int) {
	start, end := m.volumeBarBounds(width)
	if start < 0 || end <= start {
		return
	}
	span := end - start - 1
	if span < 1 {
		span = 1
	}
	m.setVolume((x - start) * 100 / span)
}

func (m *Model) handleMouseMotion(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	w, _ := m.dims()
	if m.volDragging {
		m.setVolumeFromX(msg.X, w)
		return m, nil
	}
	if m.coverMode || len(m.dragPaths) == 0 {
		return m, nil
	}
	if !m.dragActive {
		if absInt(msg.X-m.dragStartX)+absInt(msg.Y-m.dragStartY) < 3 {
			return m, nil
		}
		m.dragActive = true
	}
	m.dragTarget = m.playlistAt(msg.X, msg.Y)
	return m, nil
}

func (m *Model) handleMouseRelease(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.volDragging {
		m.volDragging = false
		return m, nil
	}
	if m.dragActive {
		return m, m.finishTrackDrag()
	}
	m.resetDrag()
	return m, nil
}

func (m *Model) contentH() int {
	_, _, contentH, _, _, _ := m.layout()
	return contentH
}

// handleModalMouse adds click and wheel support to the download list.
func (m *Model) handleModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.modal == modalHelp {
		if msg.Button == tea.MouseButtonWheelUp {
			m.modalCursor -= 3
			if m.modalCursor < 0 {
				m.modalCursor = 0
			}
		} else if msg.Button == tea.MouseButtonWheelDown {
			m.modalCursor += 3
		}
		return m, nil
	}
	if m.modal == modalAddToPlaylist {
		items := m.playlists.List()
		if len(items) == 0 {
			return m, nil
		}
		if msg.Button == tea.MouseButtonWheelUp {
			m.modalCursor--
		} else if msg.Button == tea.MouseButtonWheelDown {
			m.modalCursor++
		} else if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			w, _ := m.dims()
			_, _, contentH, _, _, _ := m.layout()
			width := modalWidth(w)
			height := modalHeight(contentH, minInt(18, 8+len(items)))
			left := (w - width) / 2
			top := (contentH - height) / 2
			rows := maxInt(1, height-6)
			offset := 0
			if m.modalCursor >= rows {
				offset = m.modalCursor - rows + 1
			}
			row := msg.Y - (top + 4)
			if msg.X >= left && msg.X < left+width && row >= 0 && row < rows {
				idx := offset + row
				if idx >= 0 && idx < len(items) {
					m.modalCursor = idx
				}
			}
		}
		if m.modalCursor < 0 {
			m.modalCursor = 0
		}
		if m.modalCursor >= len(items) {
			m.modalCursor = len(items) - 1
		}
		return m, nil
	}
	if m.modal == modalAddLink && len(m.linkResults) > 0 {
		w, _ := m.dims()
		_, _, contentH, _, _, _ := m.layout()
		width := modalWidth(w)
		visible := m.searchResultRows(contentH)
		extra := 0
		if m.auditionStatus() != "" {
			extra = 1
		}
		height := modalHeight(contentH, 10+visible+extra)
		left := (w - width) / 2
		top := (contentH - height) / 2
		start := m.searchResultStart(visible)

		if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
			m.stopAudition()
			if msg.Button == tea.MouseButtonWheelUp {
				m.linkCursor--
			} else {
				m.linkCursor++
			}
			if m.linkCursor < 0 {
				m.linkCursor = 0
			}
			if m.linkCursor >= len(m.linkResults) {
				m.linkCursor = len(m.linkResults) - 1
			}
			return m, nil
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			if msg.X < left || msg.X >= left+width {
				return m, nil
			}
			row := msg.Y - (top + 7)
			if row < 0 || row >= visible {
				return m, nil
			}
			index := start + row
			if index < 0 || index >= len(m.linkResults) {
				return m, nil
			}
			m.stopAudition()
			m.linkCursor = index
			if msg.Ctrl {
				m.toggleSearchSelection()
			}
		}
		return m, nil
	}
	if m.modal != modalDownloads {
		return m, nil
	}
	m.refreshJobs()
	_, _, contentH, _, _, _ := m.layout()
	w, _ := m.dims()
	width := minInt(86, maxInt(48, w-8))
	desired := 22
	if len(m.jobs) == 0 {
		desired = 8
	}
	height := modalHeight(contentH, desired)
	left := (w - width) / 2
	top := (contentH - height) / 2

	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		if msg.Button == tea.MouseButtonWheelUp {
			m.downloadsCur--
		} else {
			m.downloadsCur++
		}
		if m.downloadsCur < 0 {
			m.downloadsCur = 0
		}
		if m.downloadsCur >= len(m.jobs) {
			m.downloadsCur = maxInt(0, len(m.jobs)-1)
		}
		return m, nil
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	if msg.X < left || msg.X >= left+width {
		return m, nil
	}
	items := m.downloadListItems()
	selected := m.selectedDownloadItem(items)
	rows := maxInt(1, height-2-5)
	offset := 0
	if selected >= rows {
		offset = selected - rows + 1
	}
	// Header (1 line inside), blank line, then one line per job or group.
	row := msg.Y - (1 + top + 3)
	if row < 0 || row >= rows {
		return m, nil
	}
	idx := offset + row
	if idx < 0 || idx >= len(items) {
		return m, nil
	}
	if items[idx].header {
		return m, nil
	}
	m.downloadsCur = items[idx].jobIndex
	return m, nil
}
