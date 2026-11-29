package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// coverAnim selects the ASCII animation drawn in the middle pane of the
// full-screen cover. Every variant is printable ASCII only, so it survives the
// ascii glyph mode, `-color none` and every theme.
type coverAnim int

const (
	animDonut coverAnim = iota
	animCube
	animSphere
	animHelix
	animSpiral
	animStars
	animPlasma
	animRipples
	animRain
	coverAnimCount
)

// name is the short label shown in the pane title and in the toast.
func (a coverAnim) name() string {
	switch a {
	case animCube:
		return "cube"
	case animSphere:
		return "sphere"
	case animHelix:
		return "helix"
	case animSpiral:
		return "spiral"
	case animStars:
		return "stars"
	case animPlasma:
		return "plasma"
	case animRipples:
		return "ripples"
	case animRain:
		return "rain"
	default:
		return "donut"
	}
}

func (a coverAnim) String() string { return a.name() }

// cycleCoverAnim advances to the next animation; delta may be negative to go
// back through the list.
func (m *Model) cycleCoverAnim(delta int) {
	next := (int(m.coverAnim) + delta) % int(coverAnimCount)
	if next < 0 {
		next += int(coverAnimCount)
	}
	m.coverAnim = coverAnim(next)
	m.setToast("Visualizer: "+m.coverAnim.name(), toastInfo, 1500*time.Millisecond)
}

// renderVisualizer draws the middle pane of the cover screen: the box, its
// title and the current animation frame.
func (m *Model) renderVisualizer(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	if innerW < 1 || innerH < 1 {
		return renderBox("Visualizer", nil, width, height, colFaint, colAccent)
	}
	anim := m.coverAnim
	if anim < 0 || anim >= coverAnimCount {
		anim = animDonut
	}
	frame := m.spinner
	energy := m.audioEnergy()
	var lines []string
	switch anim {
	case animCube:
		lines = renderCube(innerW, innerH, frame)
	case animSphere:
		lines = renderSphere(innerW, innerH, frame)
	case animHelix:
		lines = renderHelix(innerW, innerH, frame)
	case animSpiral:
		lines = renderSpiral(innerW, innerH, frame, energy)
	case animStars:
		lines = renderStars(innerW, innerH, frame)
	case animPlasma:
		lines = renderPlasma(innerW, innerH, frame, energy)
	case animRipples:
		lines = renderRipples(innerW, innerH, frame, energy)
	case animRain:
		lines = renderRain(innerW, innerH, frame, energy)
	default:
		lines = renderDonut(innerW, innerH, frame)
	}
	for i, line := range lines {
		lines[i] = fitLine(line, innerW)
	}
	for len(lines) < innerH {
		lines = append(lines, strings.Repeat(" ", innerW))
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	title := fmt.Sprintf("Visualizer%s%d/%d%s%s", currentGlyphs.Separator,
		int(anim)+1, int(coverAnimCount), currentGlyphs.Separator, anim.name())
	return renderBox(title, lines, width, height, colFaint, colAccent2)
}

// audioEnergy is the average spectrum level, used to drive the speed of the
// variants that react to the music.
func (m *Model) audioEnergy() float64 {
	if len(m.spectrum) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range m.spectrum {
		sum += clamp01(v)
	}
	return sum / float64(len(m.spectrum))
}

// animPalette builds a colour ramp from the theme accent colours and returns
// the raw escape sequences, so the renderer can switch colours without the
// reset that a lipgloss style emits around every cell.
func animPalette(steps int) []string {
	if steps < 2 {
		steps = 2
	}
	out := make([]string, steps)
	if activeColorProfile == ColorTrueColor {
		r1, g1, b1 := hexRGB(string(colAccent))
		r2, g2, b2 := hexRGB(string(colAccent2))
		for i := range out {
			t := float64(i) / float64(steps-1)
			out[i] = colorSequence(lipgloss.Color(fmt.Sprintf("#%02X%02X%02X",
				int(float64(r1)+(float64(r2-r1)*t)),
				int(float64(g1)+(float64(g2-g1)*t)),
				int(float64(b1)+(float64(b2-b1)*t)))), false)
		}
		return out
	}
	base := []lipgloss.Color{colFaint, colDim, colText, colAccent, colAccent2}
	for i := range out {
		out[i] = colorSequence(base[i*len(base)/steps], false)
	}
	return out
}

// animLines turns a cell grid into styled lines. Consecutive cells that share a
// character and a shade are emitted as one run; the colour sequence is written
// only when the shade changes, which keeps the output small on wide panes.
func animLines(chars []rune, shade []int, w, h int, palette []string) []string {
	if w <= 0 || h <= 0 || len(palette) == 0 {
		return nil
	}
	shadeAt := func(i int) int {
		if i < 0 || i >= len(shade) {
			return 0
		}
		s := shade[i]
		if s < 0 {
			return 0
		}
		if s >= len(palette) {
			return len(palette) - 1
		}
		return s
	}
	charAt := func(i int) rune {
		if i < 0 || i >= len(chars) {
			return ' '
		}
		return chars[i]
	}
	lines := make([]string, h)
	var b strings.Builder
	for y := 0; y < h; y++ {
		b.Reset()
		active := ""
		for x := 0; x < w; {
			idx := y*w + x
			ch, st := charAt(idx), shadeAt(idx)
			run := x + 1
			for run < w {
				next := y*w + run
				if charAt(next) != ch || shadeAt(next) != st {
					break
				}
				run++
			}
			text := strings.Repeat(string(ch), run-x)
			if ch == ' ' {
				// Spaces stay part of the current colour: it is invisible on
				// them and saves a pointless reset.
				b.WriteString(text)
			} else {
				if seq := palette[st]; seq != active {
					b.WriteString(seq)
					active = seq
				}
				b.WriteString(text)
			}
			x = run
		}
		if active != "" {
			b.WriteString("\x1b[0m")
		}
		lines[y] = b.String()
	}
	return lines
}

const (
	// animFieldRamp is for effects where the background is really empty.
	animFieldRamp = " .:-=+*#%@"
	// animSolidRamp shades solid surfaces: the darkest cell is still a glyph so
	// the object keeps its silhouette.
	animSolidRamp = ".,-~:;=!*#$@"
	// animAspect corrects the roughly 2:1 terminal cell ratio in 3D variants.
	animAspect = 0.5
)

type animVec struct{ x, y, z float64 }

// rotateAnim applies a Y rotation followed by an X rotation.
func rotateAnim(v animVec, ay, ax float64) animVec {
	cy, sy := math.Cos(ay), math.Sin(ay)
	v = animVec{x: v.x*cy + v.z*sy, y: v.y, z: -v.x*sy + v.z*cy}
	cx, sx := math.Cos(ax), math.Sin(ax)
	return animVec{x: v.x, y: v.y*cx - v.z*sx, z: v.y*sx + v.z*cx}
}

// rotateAnimInv undoes rotateAnim.
func rotateAnimInv(v animVec, ay, ax float64) animVec {
	cx, sx := math.Cos(-ax), math.Sin(-ax)
	v = animVec{x: v.x, y: v.y*cx - v.z*sx, z: v.y*sx + v.z*cx}
	cy, sy := math.Cos(-ay), math.Sin(-ay)
	return animVec{x: v.x*cy + v.z*sy, y: v.y, z: -v.x*sy + v.z*cy}
}

func normalizeAnimVec(v animVec) animVec {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-9 {
		return animVec{}
	}
	return animVec{v.x / l, v.y / l, v.z / l}
}

// projectAnim maps a rotated point onto the cell grid. depth is 1/z, so a
// bigger value means closer to the viewer.
func projectAnim(p animVec, w, h int, scale, cam float64) (int, int, float64, bool) {
	z := p.z + cam
	if z < 0.15 {
		return 0, 0, 0, false
	}
	inv := 1 / z
	x := int(float64(w)/2 + scale*inv*p.x)
	y := int(float64(h)/2 - scale*inv*p.y*animAspect)
	if x < 0 || x >= w || y < 0 || y >= h {
		return 0, 0, 0, false
	}
	return x, y, inv, true
}

// renderDonut is the classic rotating torus, projected into the terminal grid
// with a z-buffer.
func renderDonut(w, h int, frame int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(len(animSolidRamp))
	chars := make([]rune, w*h)
	bright := make([]float64, w*h)
	shade := make([]int, w*h)
	zbuf := make([]float64, w*h)
	for i := range chars {
		chars[i] = ' '
	}

	thetaN, phiN := 72, 168
	if w < 32 || h < 12 {
		thetaN, phiN = 48, 120
	}
	A := float64(frame) * 0.075
	B := float64(frame) * 0.105
	cosA, sinA := math.Cos(A), math.Sin(A)
	cosB, sinB := math.Cos(B), math.Sin(B)
	const (
		r1 = 1.0
		r2 = 2.0
		k2 = 5.0
	)
	// Terminal cells are about twice as tall as wide; compress the vertical
	// projection so the torus stays round instead of becoming an egg.
	scale := float64(w) * 0.62
	if limit := float64(h) * 1.35; scale > limit {
		scale = limit
	}
	cx, cy := float64(w)/2, float64(h)/2

	for ti := 0; ti < thetaN; ti++ {
		theta := 2 * math.Pi * float64(ti) / float64(thetaN)
		costheta, sintheta := math.Cos(theta), math.Sin(theta)
		for pi := 0; pi < phiN; pi++ {
			phi := 2 * math.Pi * float64(pi) / float64(phiN)
			cosphi, sinphi := math.Cos(phi), math.Sin(phi)
			circlex := r2 + r1*cosphi
			circley := r1 * sinphi
			x := circlex*(cosB*costheta+sinA*sinB*sintheta) - circley*cosA*sinB
			y := circlex*(sinB*costheta-sinA*cosB*sintheta) + circley*cosA*cosB
			z := k2 + cosA*circlex*sintheta + circley*sinA
			if z <= 0 {
				continue
			}
			ooz := 1 / z
			xp := int(cx + scale*ooz*x)
			yp := int(cy - scale*ooz*y*animAspect - 0.5)
			if xp < 0 || xp >= w || yp < 0 || yp >= h {
				continue
			}
			luminance := cosphi*costheta*sinB - cosA*cosphi*sintheta - sinA*sinphi +
				cosB*(cosA*sinphi-cosphi*sintheta*sinA)
			idx := yp*w + xp
			if ooz > zbuf[idx] {
				zbuf[idx] = ooz
				bright[idx] = luminance
			}
		}
	}

	for i := range chars {
		if zbuf[i] == 0 {
			continue
		}
		l := clamp01(bright[i])
		pos := int(l * float64(len(animSolidRamp)))
		if pos >= len(animSolidRamp) {
			pos = len(animSolidRamp) - 1
		}
		chars[i] = rune(animSolidRamp[pos])
		shade[i] = pos * len(palette) / len(animSolidRamp)
	}
	return animLines(chars, shade, w, h, palette)
}

// renderCube draws a solid shaded cube rotating on two axes. Every cell is a
// ray cast through the cube, so the silhouette stays crisp at any size.
func renderCube(w, h int, frame int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(len(animSolidRamp))
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}

	ay := float64(frame)*0.09 + 0.6
	ax := 0.55 + 0.13*math.Sin(float64(frame)*0.05)
	light := normalizeAnimVec(animVec{-0.45, 0.55, -0.70})
	scale := math.Min(float64(w)*0.9, float64(h)*1.8)
	const cam = 5.0
	face := make([]int, w*h)
	for i := range face {
		face[i] = -1
	}
	cx, cy := float64(w)/2, float64(h)/2
	for y := 0; y < h; y++ {
		dy := -(float64(y) - cy) / (scale * animAspect)
		for x := 0; x < w; x++ {
			dx := (float64(x) - cx) / scale
			dir := normalizeAnimVec(animVec{dx, dy, 1})
			origin := animVec{0, 0, -cam}
			normal, id, ok := cubeHit(rotateAnimInv(origin, ay, ax), rotateAnimInv(dir, ay, ax))
			if !ok {
				continue
			}
			rotN := rotateAnim(normal, ay, ax)
			brightness := clamp01((rotN.x*light.x + rotN.y*light.y + rotN.z*light.z + 0.35) / 1.35)
			// Faces stay dim so the bright wireframe edges carry the shape.
			pos := int(brightness * 6)
			idx := y*w + x
			chars[idx] = rune(animSolidRamp[pos])
			shade[idx] = pos * len(palette) / len(animSolidRamp)
			face[idx] = id
		}
	}
	// Highlight the face boundaries so the cube keeps reading as a cube even
	// when it turns edge-on to the camera.
	neighbors := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if face[idx] < 0 {
				continue
			}
			edge := false
			for _, d := range neighbors {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= w || ny >= h {
					edge = true
					break
				}
				if face[ny*w+nx] != face[idx] {
					edge = true
					break
				}
			}
			if edge {
				chars[idx] = rune(animSolidRamp[len(animSolidRamp)-1])
				shade[idx] = len(palette) - 1
			}
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// cubeHit intersects a ray with the cube [-1,1]^3 and returns the face normal
// in the cube's own space plus an id of the face that was hit.
func cubeHit(o, d animVec) (animVec, int, bool) {
	tmin := math.Inf(-1)
	tmax := math.Inf(1)
	hitAxis := -1
	hitSign := 0.0
	slabs := [3]struct {
		o, d float64
		axis int
	}{{o.x, d.x, 0}, {o.y, d.y, 1}, {o.z, d.z, 2}}
	for _, s := range slabs {
		if math.Abs(s.d) < 1e-9 {
			if s.o < -1 || s.o > 1 {
				return animVec{}, 0, false
			}
			continue
		}
		t1 := (-1 - s.o) / s.d
		t2 := (1 - s.o) / s.d
		sign := -1.0
		if t1 > t2 {
			t1, t2 = t2, t1
			sign = 1.0
		}
		if t1 > tmin {
			tmin = t1
			hitAxis = s.axis
			hitSign = sign
		}
		if t2 < tmax {
			tmax = t2
		}
		if tmin > tmax {
			return animVec{}, 0, false
		}
	}
	if hitAxis < 0 || tmin < 0 {
		return animVec{}, 0, false
	}
	n := animVec{}
	switch hitAxis {
	case 0:
		n.x = hitSign
	case 1:
		n.y = hitSign
	default:
		n.z = hitSign
	}
	id := hitAxis * 2
	if hitSign > 0 {
		id++
	}
	return n, id, true
}

// renderSphere draws a shaded globe with meridians and parallels that turn with
// the rotation. The surface is traced per cell, so it stays smooth.
func renderSphere(w, h int, frame int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(len(animSolidRamp))
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}

	ay := float64(frame) * 0.055
	ax := 0.32 + 0.10*math.Sin(float64(frame)*0.02)
	light := normalizeAnimVec(animVec{-0.55, 0.45, -0.70})
	rx := math.Min(float64(w)*0.42, float64(h)*0.9)
	ry := rx * animAspect
	cx, cy := float64(w)/2, float64(h)/2
	for y := 0; y < h; y++ {
		vy := (float64(y) - cy) / math.Max(1, ry)
		for x := 0; x < w; x++ {
			vx := (float64(x) - cx) / math.Max(1, rx)
			r2 := vx*vx + vy*vy
			if r2 >= 1 {
				continue
			}
			normal := animVec{vx, vy, -math.Sqrt(1 - r2)}
			obj := rotateAnimInv(normal, ay, ax)
			lon := math.Atan2(obj.z, obj.x)
			lat := math.Asin(math.Max(-1, math.Min(1, obj.y)))
			// Grid lines are drawn where the sines cross zero.
			grid := math.Min(math.Abs(math.Sin(lon*4)), math.Abs(math.Sin(lat*4)))
			tex := 0.5 + 0.5*(1-clamp01(grid*4))
			dot := normal.x*light.x + normal.y*light.y + normal.z*light.z
			lit := clamp01((dot + 0.45) / 1.45)
			level := clamp01((0.25 + 0.75*lit) * tex)
			pos := int(level * float64(len(animSolidRamp)-1))
			idx := y*w + x
			chars[idx] = rune(animSolidRamp[pos])
			shade[idx] = pos * len(palette) / len(animSolidRamp)
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// renderHelix draws a rotating double helix with rungs between the strands.
func renderHelix(w, h int, frame int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	const steps = 5
	palette := animPalette(steps)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}

	points := maxInt(24, h*2)
	amp := float64(w) * 0.26
	cx := float64(w) / 2
	t := float64(frame) * 0.10

	plot := func(x, y int, ch rune, style int) {
		if x < 0 || x >= w || y < 0 || y >= h {
			return
		}
		idx := y*w + x
		chars[idx] = ch
		shade[idx] = style
	}
	for i := 0; i < points; i++ {
		yf := float64(i) / float64(points)
		y := int(yf * float64(h-1))
		a := yf*math.Pi*4 + t
		x0 := cx + amp*math.Sin(a)
		x1 := cx + amp*math.Sin(a+math.Pi)
		if i%6 == 0 {
			lo, hi := int(math.Min(x0, x1)), int(math.Max(x0, x1))
			for x := lo + 1; x < hi; x++ {
				plot(x, y, '-', 1)
			}
		}
		// Back strand first, so the front one wins where they cross.
		if math.Cos(a) < 0 {
			plot(int(x0), y, '.', 2)
		}
		if math.Cos(a+math.Pi) < 0 {
			plot(int(x1), y, '.', 2)
		}
		if math.Cos(a) >= 0 {
			plot(int(x0), y, 'O', steps-1)
		}
		if math.Cos(a+math.Pi) >= 0 {
			plot(int(x1), y, 'O', steps-1)
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// renderSpiral draws three logarithmic galaxy arms turning around a bright
// core; the music speeds the rotation up.
func renderSpiral(w, h int, frame int, energy float64) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(8)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}
	cx, cy := float64(w)/2, float64(h)/2
	t := float64(frame) * 0.10
	speed := 0.8 + 1.4*clamp01(energy)
	maxR := math.Hypot(cx*animAspect, cy)
	for y := 0; y < h; y++ {
		dy := float64(y) - cy
		for x := 0; x < w; x++ {
			dx := (float64(x) - cx) * animAspect
			r := math.Hypot(dx, dy)
			angle := math.Atan2(dy, dx)
			phase := 3*angle + math.Log(r+1)*6 - t*2.4*speed
			// Distance to the nearest arm, 0 right on the arm.
			d := 0.5 - 0.5*math.Cos(phase)
			arms := math.Exp(-d * d * 34)
			fade := clamp01(1 - r/(maxR*0.95))
			core := clamp01(1 - r/(maxR*0.25))
			level := clamp01(arms*fade*1.1 + core*0.85)
			if level < 0.1 {
				continue
			}
			pos := int(level * float64(len(animFieldRamp)-1))
			if pos == 0 {
				continue
			}
			idx := y*w + x
			chars[idx] = rune(animFieldRamp[pos])
			shade[idx] = pos * (len(palette) - 1) / (len(animFieldRamp) - 1)
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// renderStars flies through a field of stars with a simple perspective.
func renderStars(w, h int, frame int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	const steps = 6
	const count = 280
	const depthRange = 14.0
	palette := animPalette(steps)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	depth := make([]float64, w*h)
	for i := range chars {
		chars[i] = ' '
	}

	cx, cy := float64(w)/2, float64(h)/2
	scale := float64(w) * 0.45
	for i := 0; i < count; i++ {
		seed := hash32(uint32(i)*2654435761 + 0x51ed270b)
		sx := (rand01(seed) - 0.5) * 2
		sy := (rand01(seed>>7) - 0.5) * 2
		start := rand01(seed>>13) * depthRange
		z := math.Mod(start-float64(frame)*0.5, depthRange)
		if z < 0.7 {
			z += depthRange
		}
		inv := 1 / z
		x := int(cx + scale*inv*sx)
		y := int(cy - scale*inv*sy*animAspect)
		if x < 0 || x >= w || y < 0 || y >= h {
			continue
		}
		idx := y*w + x
		if inv < depth[idx] {
			continue
		}
		depth[idx] = inv
		near := clamp01(1 - z/depthRange)
		ch := '+'
		switch {
		case near > 0.82:
			ch = '@'
		case near > 0.62:
			ch = '#'
		case near > 0.42:
			ch = '*'
		case near > 0.2:
			ch = ':'
		}
		chars[idx] = ch
		shade[idx] = 1 + int(near*float64(steps-1))
		if shade[idx] > steps-1 {
			shade[idx] = steps - 1
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// renderPlasma draws an audio-reactive sine plasma. Samples are doubled
// horizontally so the result looks chunky and the renderer emits fewer
// escape sequences.
func renderPlasma(w, h int, frame int, energy float64) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(8)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}
	t := float64(frame) * 0.09
	speed := 0.7 + 1.8*clamp01(energy)
	cx, cy := float64(w)/2, float64(h)/2
	for x := 0; x < w; x += 2 {
		fx := float64(x)
		for y := 0; y < h; y++ {
			fy := float64(y)
			v := math.Sin(fx*0.11+t*speed) +
				math.Sin(fy*0.17-t*speed*0.8) +
				math.Sin((fx+fy)*0.06+t*speed*0.6)
			dx := (fx - cx) / math.Max(1, cx)
			dy := (fy - cy) / math.Max(1, cy)
			v += math.Sin(math.Sqrt(dx*dx+dy*dy)*9 - t*speed*1.2)
			n := clamp01((v + 4) / 8)
			pos := int(n * float64(len(animFieldRamp)-1))
			ch := rune(animFieldRamp[pos])
			sh := pos * (len(palette) - 1) / (len(animFieldRamp) - 1)
			idx := y*w + x
			chars[idx] = ch
			shade[idx] = sh
			if x+1 < w {
				chars[idx+1] = ch
				shade[idx+1] = sh
			}
		}
	}
	return animLines(chars, shade, w, h, palette)
}

// renderRipples draws interference rings from two moving sources; the music
// loudness makes the water rougher.
func renderRipples(w, h int, frame int, energy float64) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	palette := animPalette(8)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}
	t := float64(frame) * 0.09
	amp := 1.0 + 0.9*clamp01(energy)
	sources := [2]struct{ x, y, phase float64 }{
		{float64(w)/2 + math.Sin(t*1.1)*float64(w)*0.20, float64(h)/2 + math.Cos(t*0.7)*float64(h)*0.18, 0},
		{float64(w)/2 - math.Sin(t*0.8+1.7)*float64(w)*0.24, float64(h)/2 - math.Cos(t*0.9)*float64(h)*0.20, 2.1},
	}
	for y := 0; y < h; y++ {
		fy := float64(y)
		for x := 0; x < w; x++ {
			fx := float64(x)
			v := 0.0
			for _, s := range sources {
				dx := (fx - s.x) * animAspect
				dy := fy - s.y
				v += math.Sin(math.Hypot(dx, dy)*0.55-t*3.0+s.phase) / 2
			}
			n := clamp01((v*amp + 1) / 2)
			// Square the level so the troughs fall away and the rings stand out.
			n *= n
			if n < 0.18 {
				continue
			}
			pos := int(n * float64(len(animFieldRamp)-1))
			if pos == 0 {
				continue
			}
			idx := y*w + x
			chars[idx] = rune(animFieldRamp[pos])
			shade[idx] = pos * (len(palette) - 1) / (len(animFieldRamp) - 1)
		}
	}
	return animLines(chars, shade, w, h, palette)
}

const rainGlyphs = "01<>[]{}|/\\*+=-:.~^"

// hash32 is a cheap integer mixer used to give every rain column a stable
// pseudo-random phase without keeping per-column state in the model.
func hash32(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}

func rand01(x uint32) float64 {
	return float64(hash32(x)) / float64(math.MaxUint32)
}

// renderRain draws digital rain: falling columns whose speed and length are
// fixed per column and whose leading edge brightens with the music.
func renderRain(w, h int, frame int, energy float64) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	const steps = 6
	palette := animPalette(steps)
	chars := make([]rune, w*h)
	shade := make([]int, w*h)
	for i := range chars {
		chars[i] = ' '
	}
	glow := 0.55 + 0.45*clamp01(energy)
	for x := 0; x < w; x++ {
		seed := hash32(uint32(x)*2654435761 + 0x9e3779b9)
		// Leave some columns idle so the rain reads as columns instead of a
		// solid texture.
		if rand01(seed>>19) < 0.15 {
			continue
		}
		speed := 0.22 + 0.85*rand01(seed)
		trail := 4 + int(rand01(seed>>7)*float64(maxInt(4, h/2)))
		phase := rand01(seed>>13) * float64(h+trail)
		head := math.Mod(float64(frame)*speed+phase, float64(h+trail)) - float64(trail)
		top := int(math.Floor(head))
		// Keep one glyph per drop for a few frames so the trail does not
		// flicker on every tick.
		glyph := rune(rainGlyphs[int(hash32(uint32(x)*7919+uint32(frame)/6))%len(rainGlyphs)])
		for k := 0; k < trail; k++ {
			y := top - k
			if y < 0 || y >= h {
				continue
			}
			idx := y*w + x
			chars[idx] = glyph
			fade := 1 - float64(k)/float64(trail)
			s := int(fade * glow * float64(steps-1))
			if k == 0 {
				s = steps - 1
			}
			if s < 0 {
				s = 0
			}
			if s > steps-1 {
				s = steps - 1
			}
			shade[idx] = s
		}
	}
	return animLines(chars, shade, w, h, palette)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
