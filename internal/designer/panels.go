package designer

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Panel split widths (in pixels). The side panels keep these widths across
// window resizes; the center (canvas) takes whatever remains. Widths are
// clamped so the palette never goes below panelLeftMinW, the inspector
// never below panelRightMinW, and the canvas keeps at least
// panelCenterMinW whenever the window is big enough.
const (
	panelDividerThickness = 6

	panelLeftDefaultW  = 220
	panelRightDefaultW = 320

	panelLeftMinW   = 140
	panelRightMinW  = 240
	panelCenterMinW = 320
)

// panelSplit lays out three full-height sections (palette | canvas |
// inspector) separated by draggable dividers. Unlike container.HSplit it
// does not clamp to the canvas's (large) minimum size, which would squeeze
// the side panels when the window is smaller than the design surface.
type panelSplit struct {
	widget.BaseWidget

	left   fyne.CanvasObject
	center fyne.CanvasObject
	right  fyne.CanvasObject

	leftW  float32
	rightW float32

	// onChange, if set, runs when a divider drag ends or is reset
	// (used by the designer to persist panel widths).
	onChange func()

	dividerL *panelDivider
	dividerR *panelDivider
}

var _ fyne.CanvasObject = (*panelSplit)(nil)

func newPanelSplit(left, center, right fyne.CanvasObject) *panelSplit {
	s := &panelSplit{
		left:   left,
		center: center,
		right:  right,
		leftW:  panelLeftDefaultW,
		rightW: panelRightDefaultW,
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *panelSplit) CreateRenderer() fyne.WidgetRenderer {
	s.dividerL = newPanelDivider(s, true)
	s.dividerR = newPanelDivider(s, false)
	return &panelSplitRenderer{
		s:       s,
		objects: []fyne.CanvasObject{s.left, s.dividerL, s.center, s.dividerR, s.right},
	}
}

// clampedWidths resolves the desired panel widths against a total width,
// honoring the minimums (shrinking the right panel first, then the left).
func (s *panelSplit) clampedWidths(total float32) (lw, cw, rw float32) {
	avail := total - 2*panelDividerThickness
	if avail < 0 {
		avail = 0
	}
	lw, rw = s.leftW, s.rightW
	if lw < panelLeftMinW {
		lw = panelLeftMinW
	}
	if rw < panelRightMinW {
		rw = panelRightMinW
	}
	cw = avail - lw - rw
	if cw < panelCenterMinW {
		deficit := panelCenterMinW - cw
		if take := min(deficit, rw-panelRightMinW); take > 0 {
			rw -= take
			deficit -= take
		}
		if take := min(deficit, lw-panelLeftMinW); take > 0 {
			lw -= take
			deficit -= take
		}
		cw = avail - lw - rw
	}
	if cw < 0 {
		// Extremely narrow window: scale the panels proportionally.
		cw = 0
		if sum := lw + rw; sum > 0 && avail > 0 {
			lw = lw * avail / sum
			rw = avail - lw
		} else {
			lw, rw = 0, 0
		}
	}
	return lw, cw, rw
}

// clampStored writes the clamped widths back so dragging stays stable.
func (s *panelSplit) clampStored(total float32) {
	s.leftW, _, s.rightW = s.clampedWidths(total)
}

type panelSplitRenderer struct {
	s       *panelSplit
	objects []fyne.CanvasObject
}

func (r *panelSplitRenderer) Layout(size fyne.Size) {
	s := r.s
	lw, cw, rw := s.clampedWidths(size.Width)
	t := float32(panelDividerThickness)
	h := size.Height

	s.left.Resize(fyne.NewSize(lw, h))
	s.left.Move(fyne.NewPos(0, 0))
	if s.dividerL != nil {
		s.dividerL.Resize(fyne.NewSize(t, h))
		s.dividerL.Move(fyne.NewPos(lw, 0))
	}
	s.center.Resize(fyne.NewSize(cw, h))
	s.center.Move(fyne.NewPos(lw+t, 0))
	if s.dividerR != nil {
		s.dividerR.Resize(fyne.NewSize(t, h))
		s.dividerR.Move(fyne.NewPos(lw+t+cw, 0))
	}
	s.right.Resize(fyne.NewSize(rw, h))
	s.right.Move(fyne.NewPos(lw+t+cw+t, 0))
}

func (r *panelSplitRenderer) MinSize() fyne.Size {
	return fyne.NewSize(panelLeftMinW+panelCenterMinW+panelRightMinW+2*panelDividerThickness, 240)
}

func (r *panelSplitRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *panelSplitRenderer) Refresh() {
	for _, o := range r.objects {
		o.Refresh()
	}
	r.Layout(r.s.Size())
}

func (r *panelSplitRenderer) Destroy() {}

// panelDivider is one draggable divider bar of a panelSplit.
type panelDivider struct {
	widget.BaseWidget

	split    *panelSplit
	leftSide bool // true: palette/canvas divider; false: canvas/inspector
	bg       *canvas.Rectangle
	hover    bool
}

var _ fyne.Draggable = (*panelDivider)(nil)
var _ fyne.DoubleTappable = (*panelDivider)(nil)
var _ desktop.Cursorable = (*panelDivider)(nil)
var _ desktop.Hoverable = (*panelDivider)(nil)

func newPanelDivider(s *panelSplit, leftSide bool) *panelDivider {
	d := &panelDivider{split: s, leftSide: leftSide}
	d.ExtendBaseWidget(d)
	return d
}

func (d *panelDivider) CreateRenderer() fyne.WidgetRenderer {
	d.bg = canvas.NewRectangle(theme.Color(theme.ColorNameSeparator))
	return &panelDividerRenderer{d: d, objects: []fyne.CanvasObject{d.bg}}
}

func (d *panelDivider) Cursor() desktop.Cursor { return desktop.HResizeCursor }

func (d *panelDivider) MouseIn(_ *desktop.MouseEvent) {
	d.hover = true
	d.Refresh()
}

func (d *panelDivider) MouseMoved(_ *desktop.MouseEvent) {
	d.hover = true
	d.Refresh()
}

func (d *panelDivider) MouseOut() {
	d.hover = false
	d.Refresh()
}

// Dragged resizes the adjacent panel by the drag delta.
func (d *panelDivider) Dragged(e *fyne.DragEvent) {
	s := d.split
	if d.leftSide {
		s.leftW += e.Dragged.DX
	} else {
		s.rightW -= e.Dragged.DX
	}
	s.clampStored(s.Size().Width)
	s.Refresh()
}

func (d *panelDivider) DragEnd() {
	if d.split.onChange != nil {
		d.split.onChange()
	}
}

// DoubleTapped resets panel widths to their defaults.
func (d *panelDivider) DoubleTapped(_ *fyne.PointEvent) {
	if d.leftSide {
		d.split.leftW = panelLeftDefaultW
	} else {
		d.split.rightW = panelRightDefaultW
	}
	d.split.Refresh()
	if d.split.onChange != nil {
		d.split.onChange()
	}
}

type panelDividerRenderer struct {
	d       *panelDivider
	objects []fyne.CanvasObject
}

func (r *panelDividerRenderer) Layout(size fyne.Size) {
	r.d.bg.Resize(size)
}

func (r *panelDividerRenderer) MinSize() fyne.Size {
	return fyne.NewSize(panelDividerThickness, 1)
}

func (r *panelDividerRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *panelDividerRenderer) Refresh() {
	if r.d.hover {
		r.d.bg.FillColor = theme.Color(theme.ColorNameHover)
	} else {
		r.d.bg.FillColor = theme.Color(theme.ColorNameSeparator)
	}
	r.d.bg.Refresh()
}

func (r *panelDividerRenderer) Destroy() {}

// --- persisted panel widths -------------------------------------------------

const (
	prefPanelLeftW    = "designer.panelLeftW"
	prefPanelRightW   = "designer.panelRightW"
	prefRightSplitOff = "designer.rightSplitOffset"
)

// persistPanelWidths saves the current panel widths (and the
// inspector/outline split ratio) in app preferences. Called when a
// divider drag ends or a divider is double-click reset.
func (d *Designer) persistPanelWidths() {
	prefs := appPrefs()
	if prefs == nil {
		return
	}
	if d.panels != nil {
		prefs.SetFloat(prefPanelLeftW, float64(d.panels.leftW))
		prefs.SetFloat(prefPanelRightW, float64(d.panels.rightW))
	}
	if d.rightSplit != nil {
		prefs.SetFloat(prefRightSplitOff, d.rightSplit.offset)
	}
}

// loadPanelWidths restores widths saved by persistPanelWidths (if any).
func (d *Designer) loadPanelWidths() {
	prefs := appPrefs()
	if prefs == nil {
		return
	}
	if d.panels != nil {
		if v := prefs.FloatWithFallback(prefPanelLeftW, 0); v > 0 {
			d.panels.leftW = float32(v)
		}
		if v := prefs.FloatWithFallback(prefPanelRightW, 0); v > 0 {
			d.panels.rightW = float32(v)
		}
	}
	if d.rightSplit != nil {
		if v := prefs.FloatWithFallback(prefRightSplitOff, 0); v > 0 && v < 1 {
			d.rightSplit.offset = v
		}
	}
}

// --- vertical split (inspector over outline) --------------------------------

const (
	panelRightSplitDefault = 0.62
	panelRightSplitMin     = 100 // px kept for each of inspector/outline
)

// vPanelSplit is a two-section vertical split with a draggable divider,
// used for the inspector (top) and outline (bottom) stack so its ratio
// can be persisted like the horizontal panel widths.
type vPanelSplit struct {
	widget.BaseWidget

	top    fyne.CanvasObject
	bottom fyne.CanvasObject
	offset float64 // fraction of available height given to the top section

	divider  *panelVDivider
	onChange func()
}

var _ fyne.CanvasObject = (*vPanelSplit)(nil)

func newVPanelSplit(top, bottom fyne.CanvasObject, offset float64) *vPanelSplit {
	s := &vPanelSplit{top: top, bottom: bottom, offset: offset}
	s.ExtendBaseWidget(s)
	return s
}

func (s *vPanelSplit) CreateRenderer() fyne.WidgetRenderer {
	s.divider = newPanelVDivider(s)
	return &vPanelSplitRenderer{
		s:       s,
		objects: []fyne.CanvasObject{s.top, s.divider, s.bottom},
	}
}

func (s *vPanelSplit) clampedOffset(totalH float32) float64 {
	avail := float64(totalH - panelDividerThickness)
	if avail <= 0 {
		return 0
	}
	off := s.offset
	if avail > 2*panelRightSplitMin {
		if lo := panelRightSplitMin / avail; off < lo {
			off = lo
		}
		if hi := 1 - panelRightSplitMin/avail; off > hi {
			off = hi
		}
	} else if off < 0 {
		off = 0
	} else if off > 1 {
		off = 1
	}
	return off
}

type vPanelSplitRenderer struct {
	s       *vPanelSplit
	objects []fyne.CanvasObject
}

func (r *vPanelSplitRenderer) Layout(size fyne.Size) {
	s := r.s
	avail := size.Height - panelDividerThickness
	if avail < 0 {
		avail = 0
	}
	topH := float32(s.clampedOffset(size.Height) * float64(avail))
	s.top.Resize(fyne.NewSize(size.Width, topH))
	s.top.Move(fyne.NewPos(0, 0))
	if s.divider != nil {
		s.divider.Resize(fyne.NewSize(size.Width, panelDividerThickness))
		s.divider.Move(fyne.NewPos(0, topH))
	}
	s.bottom.Resize(fyne.NewSize(size.Width, avail-topH))
	s.bottom.Move(fyne.NewPos(0, topH+panelDividerThickness))
}

func (r *vPanelSplitRenderer) MinSize() fyne.Size {
	return fyne.NewSize(160, 2*panelRightSplitMin+panelDividerThickness)
}

func (r *vPanelSplitRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *vPanelSplitRenderer) Refresh() {
	for _, o := range r.objects {
		o.Refresh()
	}
	r.Layout(r.s.Size())
}

func (r *vPanelSplitRenderer) Destroy() {}

// panelVDivider is the horizontal drag bar of a vPanelSplit.
type panelVDivider struct {
	widget.BaseWidget

	split *vPanelSplit
	bg    *canvas.Rectangle
	hover bool
}

var _ fyne.Draggable = (*panelVDivider)(nil)
var _ fyne.DoubleTappable = (*panelVDivider)(nil)
var _ desktop.Cursorable = (*panelVDivider)(nil)
var _ desktop.Hoverable = (*panelVDivider)(nil)

func newPanelVDivider(s *vPanelSplit) *panelVDivider {
	d := &panelVDivider{split: s}
	d.ExtendBaseWidget(d)
	return d
}

func (d *panelVDivider) CreateRenderer() fyne.WidgetRenderer {
	d.bg = canvas.NewRectangle(theme.Color(theme.ColorNameSeparator))
	return &panelVDividerRenderer{d: d, objects: []fyne.CanvasObject{d.bg}}
}

func (d *panelVDivider) Cursor() desktop.Cursor { return desktop.VResizeCursor }

func (d *panelVDivider) MouseIn(_ *desktop.MouseEvent) {
	d.hover = true
	d.Refresh()
}

func (d *panelVDivider) MouseMoved(_ *desktop.MouseEvent) {
	d.hover = true
	d.Refresh()
}

func (d *panelVDivider) MouseOut() {
	d.hover = false
	d.Refresh()
}

func (d *panelVDivider) Dragged(e *fyne.DragEvent) {
	s := d.split
	avail := float64(s.Size().Height - panelDividerThickness)
	if avail <= 0 {
		return
	}
	s.offset += float64(e.Dragged.DY) / avail
	s.offset = s.clampedOffset(s.Size().Height)
	s.Refresh()
}

func (d *panelVDivider) DragEnd() {
	if d.split.onChange != nil {
		d.split.onChange()
	}
}

func (d *panelVDivider) DoubleTapped(_ *fyne.PointEvent) {
	d.split.offset = panelRightSplitDefault
	d.split.Refresh()
	if d.split.onChange != nil {
		d.split.onChange()
	}
}

type panelVDividerRenderer struct {
	d       *panelVDivider
	objects []fyne.CanvasObject
}

func (r *panelVDividerRenderer) Layout(size fyne.Size) {
	r.d.bg.Resize(size)
}

func (r *panelVDividerRenderer) MinSize() fyne.Size {
	return fyne.NewSize(1, panelDividerThickness)
}

func (r *panelVDividerRenderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *panelVDividerRenderer) Refresh() {
	if r.d.hover {
		r.d.bg.FillColor = theme.Color(theme.ColorNameHover)
	} else {
		r.d.bg.FillColor = theme.Color(theme.ColorNameSeparator)
	}
	r.d.bg.Refresh()
}

func (r *panelVDividerRenderer) Destroy() {}
