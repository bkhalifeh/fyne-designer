package designer

import (
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// --- event catcher ---------------------------------------------------------
// The catcher sits on top of a designed widget inside the designer so clicks
// and drags select/move the design, instead of activating the preview widget
// (buttons, sliders, entries, ...). Outside the designer there is no catcher.

type interactionOwner interface {
	interactionObject() fyne.CanvasObject
	interactionTapped(*fyne.PointEvent)
	interactionDragged(*fyne.DragEvent)
	interactionDragEnd()
}

type eventCatcher struct {
	widget.BaseWidget
	owner interactionOwner
	bg    *canvas.Rectangle
}

var _ fyne.Tappable = (*eventCatcher)(nil)
var _ fyne.Draggable = (*eventCatcher)(nil)

func newEventCatcher(owner interactionOwner) *eventCatcher {
	c := &eventCatcher{owner: owner}
	c.ExtendBaseWidget(c)
	return c
}

func (c *eventCatcher) CreateRenderer() fyne.WidgetRenderer {
	c.bg = canvas.NewRectangle(nil)
	return &eventCatcherRenderer{c: c, objects: []fyne.CanvasObject{c.bg}}
}

type eventCatcherRenderer struct {
	c       *eventCatcher
	objects []fyne.CanvasObject
}

func (r *eventCatcherRenderer) Layout(size fyne.Size) { r.c.bg.Resize(size) }
func (r *eventCatcherRenderer) MinSize() fyne.Size {
	if r.c.owner != nil && r.c.owner.interactionObject() != nil {
		return r.c.owner.interactionObject().MinSize()
	}
	return fyne.NewSize(1, 1)
}
func (r *eventCatcherRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *eventCatcherRenderer) Refresh()                     {}
func (r *eventCatcherRenderer) Destroy()                     {}

func (c *eventCatcher) Tapped(e *fyne.PointEvent) {
	if c.owner != nil {
		c.owner.interactionTapped(e)
	}
}
func (c *eventCatcher) Dragged(e *fyne.DragEvent) {
	if c.owner != nil {
		c.owner.interactionDragged(e)
	}
}
func (c *eventCatcher) DragEnd() {
	if c.owner != nil {
		c.owner.interactionDragEnd()
	}
}

// --- select wrapper (nested widgets) ---------------------------------------

type selectWrapper struct {
	widget.BaseWidget
	d       *Designer
	node    *model.WidgetNode
	inner   fyne.CanvasObject
	border  *canvas.Rectangle
	catcher *eventCatcher
}

var _ fyne.Tappable = (*selectWrapper)(nil)
var _ fyne.Draggable = (*selectWrapper)(nil)

func newSelectWrapper(d *Designer, n *model.WidgetNode, inner fyne.CanvasObject) *selectWrapper {
	w := &selectWrapper{d: d, node: n, inner: inner}
	w.ExtendBaseWidget(w)
	return w
}

func (w *selectWrapper) interactionObject() fyne.CanvasObject { return w.inner }
func (w *selectWrapper) interactionTapped(_ *fyne.PointEvent) {
	if w.d == nil || w.node == nil {
		return
	}
	if len(w.d.selectedNodes) > 1 && w.d.isSelectedNode(w.node) {
		return // preserve multi-selection; drag to move the group
	}
	w.d.setSelected(w.node)
}
func (w *selectWrapper) interactionDragged(e *fyne.DragEvent) {
	if w.d != nil {
		w.d.nestedDrag(w.node, e)
	}
}
func (w *selectWrapper) interactionDragEnd() {
	if w.d != nil {
		w.d.nestedDragEnd(w.node)
	}
}

func (w *selectWrapper) CreateRenderer() fyne.WidgetRenderer {
	w.border = canvas.NewRectangle(nil)
	w.border.StrokeWidth = 2
	w.catcher = newEventCatcher(w)
	return &selectWrapperRenderer{w: w, objects: []fyne.CanvasObject{w.inner, w.border, w.catcher}}
}

type selectWrapperRenderer struct {
	w       *selectWrapper
	objects []fyne.CanvasObject
}

func (r *selectWrapperRenderer) Layout(size fyne.Size) {
	r.w.inner.Resize(size)
	r.w.inner.Move(fyne.NewPos(0, 0))
	r.w.border.Resize(size)
	if r.w.catcher != nil {
		r.w.catcher.Resize(size)
		r.w.catcher.Move(fyne.NewPos(0, 0))
	}
}
func (r *selectWrapperRenderer) MinSize() fyne.Size { return r.w.inner.MinSize() }
func (r *selectWrapperRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}
func (r *selectWrapperRenderer) Refresh() {
	if r.w.d != nil && r.w.d.isSelectedNode(r.w.node) {
		r.w.border.StrokeColor = theme.Color(theme.ColorNamePrimary)
	} else if r.w.d != nil && r.w.d.dropTarget == r.w.node {
		r.w.border.StrokeColor = theme.Color(theme.ColorNameSuccess)
	} else {
		r.w.border.StrokeColor = nil
	}
	canvas.Refresh(r.w.inner)
}
func (r *selectWrapperRenderer) Destroy() {}

// Tapped/Dragged on the wrapper itself (when the catcher is not the hit).
func (w *selectWrapper) Tapped(e *fyne.PointEvent)       { w.interactionTapped(e) }
func (w *selectWrapper) Dragged(e *fyne.DragEvent)       { w.interactionDragged(e) }
func (w *selectWrapper) DragEnd()                        { w.interactionDragEnd() }
func (w *selectWrapper) DoubleTapped(_ *fyne.PointEvent) { w.d.selectParent() }
func (w *selectWrapper) CreateRendererPublic() fyne.WidgetRenderer {
	return w.CreateRenderer()
}

// --- resize handles ----------------------------------------------------------

type resizeHandleKind int

const (
	handleNW resizeHandleKind = iota
	handleN
	handleNE
	handleE
	handleSE
	handleS
	handleSW
	handleW
)

func (k resizeHandleKind) west() bool  { return k == handleNW || k == handleW || k == handleSW }
func (k resizeHandleKind) east() bool  { return k == handleNE || k == handleE || k == handleSE }
func (k resizeHandleKind) north() bool { return k == handleNW || k == handleN || k == handleNE }
func (k resizeHandleKind) south() bool { return k == handleSW || k == handleS || k == handleSE }
func (k resizeHandleKind) corner() bool {
	return k == handleNW || k == handleNE || k == handleSW || k == handleSE
}

type resizeHandle struct {
	widget.BaseWidget
	wrapper *dragWrapper
	kind    resizeHandleKind
	bg      *canvas.Rectangle
}

var _ fyne.Draggable = (*resizeHandle)(nil)
var _ fyne.Tappable = (*resizeHandle)(nil)

func newResizeHandle(w *dragWrapper, kind resizeHandleKind) *resizeHandle {
	h := &resizeHandle{wrapper: w, kind: kind}
	h.ExtendBaseWidget(h)
	return h
}

func (h *resizeHandle) CreateRenderer() fyne.WidgetRenderer {
	c := theme.Color(theme.ColorNamePrimary)
	h.bg = canvas.NewRectangle(c)
	h.bg.StrokeColor = theme.Color(theme.ColorNameForeground)
	h.bg.StrokeWidth = 1
	return &resizeHandleRenderer{h: h, objects: []fyne.CanvasObject{h.bg}}
}

type resizeHandleRenderer struct {
	h       *resizeHandle
	objects []fyne.CanvasObject
}

func (r *resizeHandleRenderer) Layout(size fyne.Size) { r.h.bg.Resize(size) }
func (r *resizeHandleRenderer) MinSize() fyne.Size    { return fyne.NewSize(14, 14) }
func (r *resizeHandleRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}
func (r *resizeHandleRenderer) Refresh() {}
func (r *resizeHandleRenderer) Destroy() {}

func (h *resizeHandle) Tapped(_ *fyne.PointEvent) {
	if h.wrapper != nil && h.wrapper.d != nil {
		h.wrapper.d.setSelected(h.wrapper.node)
	}
}
func (h *resizeHandle) Dragged(e *fyne.DragEvent) {
	if h.wrapper != nil {
		h.wrapper.resizeBy(h.kind, e.Dragged)
	}
}
func (h *resizeHandle) DragEnd() {
	if h.wrapper != nil {
		h.wrapper.finishDragInteraction()
	}
}

// resizeBy applies a handle drag delta (view units) to the wrapped node.
func (w *dragWrapper) resizeBy(kind resizeHandleKind, delta fyne.Delta) {
	if w == nil || w.node == nil || w.d == nil || w.node.Bool("locked", false) {
		return
	}
	d := w.d
	if !w.historyStarted {
		d.pushHistory("Resize widget")
		w.historyStarted = true
	}
	if d.selected != w.node {
		d.setSelected(w.node)
	}
	z := d.viewZoom()
	dx, dy := delta.DX/z, delta.DY/z

	x, y := w.node.X, w.node.Y
	cur := d.effectiveRootSize(w.node)
	width, height := cur.Width, cur.Height
	startW, startH := width, height
	right, bottom := x+width, y+height

	if kind.west() {
		x += dx
		width -= dx
	}
	if kind.east() {
		width += dx
	}
	if kind.north() {
		y += dy
		height -= dy
	}
	if kind.south() {
		height += dy
	}

	// Preserve aspect ratio for inherently square-ish widgets when using corners.
	switch w.node.Type {
	case model.TypeIcon, model.TypeImage, model.TypeCircle:
		if kind.corner() && startW > 0 && startH > 0 {
			ratio := startW / startH
			if math.Abs(float64(width-startW)) >= math.Abs(float64(height-startH)) {
				height = width / ratio
			} else {
				width = height * ratio
			}
		}
	}

	minW, minH := float32(16), float32(12)
	if w.inner != nil {
		if ms := w.inner.MinSize(); ms.Width > minW {
			minW = ms.Width
		}
		if ms := w.inner.MinSize(); ms.Height > minH {
			minH = ms.Height
		}
	}
	if width < minW {
		if kind.west() {
			x -= minW - width
		}
		width = minW
	}
	if height < minH {
		if kind.north() {
			y -= minH - height
		}
		height = minH
	}
	if kind.west() && kind.corner() {
		// keep right edge anchored after aspect/clamp adjustments
		x += (right - x) - width
	}
	if kind.north() && kind.corner() {
		y += (bottom - y) - height
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	w.node.X, w.node.Y = x, y
	w.node.W, w.node.H = width, height
	w.Move(d.modelToView(fyne.NewPos(x, y)))
	w.Resize(d.modelToViewSize(fyne.NewSize(width, height)))
	w.Refresh()
}

// finishDragInteraction is shared by move-drag and resize-drag end handlers.
func (w *dragWrapper) finishDragInteraction() {
	if w == nil || w.d == nil {
		return
	}
	d := w.d
	d.canvas.hideSnapGuides()
	if w.node != nil && d.isRoot(w.node) && w.historyStarted && !w.node.Bool("locked", false) {
		abs := absolutePositionSafe(w)
		center := fyne.NewPos(abs.X+w.Size().Width/2, abs.Y+w.Size().Height/2)
		if target := d.findDropTarget(center, w.node); target != nil {
			idx := d.insertionIndexForDrop(target, w.node, center)
			if d.reparentNode(w.node, target, idx, true) {
				w.historyStarted = false
				w.dragStarts = nil
				d.setDropTarget(nil)
				d.canvas.rebuild()
				d.rebuildOutline()
				d.setSelected(w.node)
				return
			}
		}
	}
	d.setDropTarget(nil)
	w.historyStarted = false
	w.dragStarts = nil
	if w.node != nil {
		if d.selected != w.node {
			d.setSelected(w.node)
			return
		}
		d.rebuildInspector()
	}
	d.updateStatus()
	d.updateHistoryButtons()
}

// --- drop targeting ----------------------------------------------------------

func (d *Designer) setDropTarget(n *model.WidgetNode) {
	if d.dropTarget == n {
		return
	}
	old := d.dropTarget
	d.dropTarget = n
	if old != nil {
		if o := d.objects[old]; o != nil {
			canvas.Refresh(o)
		}
	}
	if n != nil {
		if o := d.objects[n]; o != nil {
			canvas.Refresh(o)
		}
	}
}

func (d *Designer) findDropTarget(abs fyne.Position, dragged *model.WidgetNode) *model.WidgetNode {
	candidates := make([]flatEntry, 0, len(d.flat))
	for _, fe := range d.flat {
		n := fe.node
		if n == dragged || isAncestor(dragged, n) || !d.canAcceptChildren(n, dragged) {
			continue
		}
		candidates = append(candidates, fe)
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].depth > candidates[j].depth })
	for _, fe := range candidates {
		obj := d.objects[fe.node]
		if obj == nil {
			continue
		}
		pos := absolutePositionSafe(obj)
		size := obj.Size()
		if size.Width <= 0 || size.Height <= 0 {
			size = obj.MinSize()
		}
		if abs.X >= pos.X && abs.Y >= pos.Y && abs.X < pos.X+size.Width && abs.Y < pos.Y+size.Height {
			return fe.node
		}
	}
	return nil
}

func (d *Designer) insertionIndexForDrop(target, dragged *model.WidgetNode, abs fyne.Position) int {
	if target == nil {
		return -1
	}
	horizontal := target.Type == model.TypeHBox
	index := 0
	for _, child := range target.Children {
		if child == dragged {
			continue
		}
		obj := d.objects[child]
		if obj == nil {
			continue
		}
		pos := absolutePositionSafe(obj)
		size := obj.Size()
		if size.Width <= 0 {
			size = obj.MinSize()
		}
		center := pos.Y + size.Height/2
		coord := abs.Y
		if horizontal {
			center = pos.X + size.Width/2
			coord = abs.X
		}
		if coord < center {
			break
		}
		index++
	}
	return index
}

// --- nested drag & drop ------------------------------------------------------

func (d *Designer) nestedDrag(n *model.WidgetNode, e *fyne.DragEvent) {
	if n == nil || n.Bool("locked", false) {
		return
	}
	if d.dragNode != n {
		d.dragNode = n
		d.dragMoved = false
		d.pushHistory("Move widget")
		d.setSelected(n)
	}
	d.dragMoved = true
	d.dragPointerAbs = e.AbsolutePosition

	modelPos := d.absoluteToModel(e.AbsolutePosition)
	eff := d.effectiveRootSize(n)
	if eff.Width < 80 {
		eff.Width = 80
	}
	if eff.Height < 30 {
		eff.Height = 30
	}
	if d.ghost == nil {
		d.ghost = makeGhost(n.Type)
		d.canvas.box.Add(d.ghost)
	}
	gx := modelPos.X - eff.Width/2
	gy := modelPos.Y - eff.Height/2
	if gx < 0 {
		gx = 0
	}
	if gy < 0 {
		gy = 0
	}
	d.ghost.Move(d.modelToView(fyne.NewPos(gx, gy)))
	d.ghost.Resize(d.modelToViewSize(eff))
	d.canvas.box.Refresh()

	target := d.findDropTarget(e.AbsolutePosition, n)
	d.setDropTarget(target)
}

func (d *Designer) nestedDragEnd(n *model.WidgetNode) {
	if n == nil {
		return
	}
	moved := d.dragMoved && d.dragNode == n
	target := d.findDropTarget(d.dragPointerAbs, n)
	d.setDropTarget(nil)
	d.dragNode = nil
	d.dragMoved = false
	d.removeGhost()
	if !moved {
		return
	}
	done := false
	if target != nil {
		idx := d.insertionIndexForDrop(target, n, d.dragPointerAbs)
		done = d.reparentNode(n, target, idx, true)
	}
	if !done && d.reparentNode(n, nil, -1, true) {
		modelPos := d.absoluteToModel(d.dragPointerAbs)
		eff := d.effectiveRootSize(n)
		surf := d.surfaceSize()
		n.X = modelPos.X - eff.Width/2
		n.Y = modelPos.Y - eff.Height/2
		if n.X < 0 {
			n.X = 0
		}
		if n.Y < 0 {
			n.Y = 0
		}
		if n.X > surf.Width-eff.Width {
			n.X = surf.Width - eff.Width
		}
		if n.Y > surf.Height-eff.Height {
			n.Y = surf.Height - eff.Height
		}
	}
	d.canvas.rebuild()
	d.rebuildOutline()
	d.setSelected(n)
}
