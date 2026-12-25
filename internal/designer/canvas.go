package designer

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// DesignCanvas is the free-form surface where top-level widgets are placed
// and dragged around. It also handles rubber-band multi-selection on empty
// areas, snap guides, and rulers.
type DesignCanvas struct {
	widget.BaseWidget

	d    *Designer
	bg   *canvas.Rectangle
	hint *canvas.Text
	box  *fyne.Container // holds the wrappers (no layout: explicit positions)

	guideV        *canvas.Rectangle
	guideH        *canvas.Rectangle
	selectionRect *canvas.Rectangle
	rulers        *fyne.Container
	lastRulerW    float32
	lastRulerH    float32
	lastRulerShow bool

	entries []*canvasEntry

	rubberActive  bool
	rubberMoved   bool
	rubberStart   fyne.Position
	rubberCurrent fyne.Position
	rubberNodes   []*model.WidgetNode
	rubberPrimary *model.WidgetNode
}

type canvasEntry struct {
	wrap *dragWrapper
	node *model.WidgetNode
}

var _ fyne.Draggable = (*DesignCanvas)(nil)
var _ fyne.Tappable = (*DesignCanvas)(nil)

// NewDesignCanvas creates an empty design surface.
func NewDesignCanvas(d *Designer) *DesignCanvas {
	c := &DesignCanvas{d: d, lastRulerW: -1, lastRulerH: -1}
	c.ExtendBaseWidget(c)
	return c
}

// MinSize gives the canvas a fixed generous size; it lives inside a scroller.
func (c *DesignCanvas) MinSize() fyne.Size {
	if c.d == nil {
		return fyne.NewSize(1100, 760)
	}
	return c.d.modelToViewSize(c.d.surfaceSize())
}

func (c *DesignCanvas) CreateRenderer() fyne.WidgetRenderer {
	c.bg = canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	c.hint = canvas.NewText("Drag widgets here, or click an item in the palette", theme.Color(theme.ColorNamePlaceHolder))
	c.hint.TextSize = 18
	c.box = container.NewWithoutLayout()

	guideColor := color.NRGBAModel.Convert(theme.Color(theme.ColorNamePrimary)).(color.NRGBA)
	guideColor.A = 180
	c.guideV = canvas.NewRectangle(guideColor)
	c.guideH = canvas.NewRectangle(guideColor)
	c.guideV.Hide()
	c.guideH.Hide()

	c.selectionRect = canvas.NewRectangle(color.Transparent)
	c.selectionRect.StrokeColor = theme.Color(theme.ColorNamePrimary)
	c.selectionRect.StrokeWidth = 1
	c.selectionRect.Hide()

	c.rulers = container.NewWithoutLayout()

	return &designCanvasRenderer{c: c, objects: []fyne.CanvasObject{
		c.bg, c.hint, c.box, c.selectionRect, c.guideV, c.guideH, c.rulers,
	}}
}

type designCanvasRenderer struct {
	c       *DesignCanvas
	objects []fyne.CanvasObject
}

func (r *designCanvasRenderer) Layout(size fyne.Size) {
	r.c.bg.Resize(size)
	r.c.box.Resize(size)
	hs := r.c.hint.MinSize()
	r.c.hint.Move(fyne.NewPos((size.Width-hs.Width)/2, (size.Height-hs.Height)/2))
	r.c.hint.Resize(hs)
	if r.c.guideV != nil {
		r.c.guideV.Resize(fyne.NewSize(2, size.Height))
	}
	if r.c.guideH != nil {
		r.c.guideH.Resize(fyne.NewSize(size.Width, 2))
	}
	if r.c.rulers != nil {
		r.c.rulers.Resize(size)
		r.c.rulers.Move(fyne.NewPos(0, 0))
		r.c.layoutRulers(size)
	}
}

func (r *designCanvasRenderer) MinSize() fyne.Size { return r.c.MinSize() }
func (r *designCanvasRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}
func (r *designCanvasRenderer) Refresh() {
	r.c.hint.Hidden = r.c.d != nil && len(r.c.d.roots) > 0
}
func (r *designCanvasRenderer) Destroy() {}

// invalidateRulers forces ruler objects to be rebuilt on next layout.
func (c *DesignCanvas) invalidateRulers() {
	c.lastRulerW, c.lastRulerH = -1, -1
}

func (c *DesignCanvas) layoutRulers(size fyne.Size) {
	if c.d == nil || c.rulers == nil {
		return
	}
	show := c.d.showRulers
	if size.Width == c.lastRulerW && size.Height == c.lastRulerH && show == c.lastRulerShow {
		return
	}
	c.lastRulerW, c.lastRulerH, c.lastRulerShow = size.Width, size.Height, show
	if !show {
		c.rulers.Objects = nil
		return
	}
	surf := c.d.surfaceSize()
	z := c.d.viewZoom()
	objs := []fyne.CanvasObject{}
	topBg := canvas.NewRectangle(theme.Color(theme.ColorNameButton))
	topBg.Resize(fyne.NewSize(size.Width, 18))
	leftBg := canvas.NewRectangle(theme.Color(theme.ColorNameButton))
	leftBg.Resize(fyne.NewSize(18, size.Height))
	objs = append(objs, topBg, leftBg)

	lineColor := theme.Color(theme.ColorNameSeparator)
	labelColor := theme.Color(theme.ColorNamePlaceHolder)
	for x := float32(0); x <= surf.Width; x += 50 {
		vx := x * z
		if vx > size.Width {
			break
		}
		y1, y2 := float32(18), float32(12)
		if int(x)%100 == 0 {
			y2 = 10
		}
		ln := canvas.NewLine(lineColor)
		ln.Position1 = fyne.NewPos(vx, y1)
		ln.Position2 = fyne.NewPos(vx, y2)
		objs = append(objs, ln)
		if int(x)%100 == 0 && x > 0 {
			t := canvas.NewText(fmt.Sprintf("%g", x), labelColor)
			t.TextSize = 9
			t.Move(fyne.NewPos(vx+2, 3))
			objs = append(objs, t)
		}
	}
	for y := float32(0); y <= surf.Height; y += 50 {
		vy := y * z
		if vy > size.Height {
			break
		}
		x1, x2 := float32(18), float32(12)
		if int(y)%100 == 0 {
			x2 = 10
		}
		ln := canvas.NewLine(lineColor)
		ln.Position1 = fyne.NewPos(x1, vy)
		ln.Position2 = fyne.NewPos(x2, vy)
		objs = append(objs, ln)
		if int(y)%100 == 0 && y > 0 {
			t := canvas.NewText(fmt.Sprintf("%g", y), labelColor)
			t.TextSize = 9
			t.Move(fyne.NewPos(3, vy+2))
			objs = append(objs, t)
		}
	}
	c.rulers.Objects = objs
}

func (c *DesignCanvas) showSnapGuides(gx, gy *float32) {
	if c.d == nil {
		return
	}
	if gx != nil && c.guideV != nil {
		vx := *gx * c.d.viewZoom()
		c.guideV.Show()
		c.guideV.Move(fyne.NewPos(vx-1, 0))
	} else if c.guideV != nil {
		c.guideV.Hide()
	}
	if gy != nil && c.guideH != nil {
		vy := *gy * c.d.viewZoom()
		c.guideH.Show()
		c.guideH.Move(fyne.NewPos(0, vy-1))
	} else if c.guideH != nil {
		c.guideH.Hide()
	}
}

func (c *DesignCanvas) hideSnapGuides() {
	if c.guideV != nil {
		c.guideV.Hide()
	}
	if c.guideH != nil {
		c.guideH.Hide()
	}
}

// Tapped on empty canvas area deselects the current widget.
func (c *DesignCanvas) Tapped(_ *fyne.PointEvent) {
	if c.d != nil {
		c.d.setSelected(nil)
	}
}

// Dragged implements rubber-band selection over empty canvas areas.
func (c *DesignCanvas) Dragged(e *fyne.DragEvent) {
	if c.d == nil {
		return
	}
	d := c.d
	cur := d.absoluteToModel(e.AbsolutePosition)
	if !c.rubberActive {
		c.rubberActive = true
		c.rubberMoved = false
		c.rubberStart = cur
		c.rubberNodes = nil
		c.rubberPrimary = nil
	}
	c.rubberCurrent = cur
	dx := cur.X - c.rubberStart.X
	dy := cur.Y - c.rubberStart.Y
	if dx < -0.01 || dx > 0.01 || dy < -0.01 || dy > 0.01 {
		c.rubberMoved = true
	}
	minX, maxX := c.rubberStart.X, cur.X
	if maxX < minX {
		minX, maxX = maxX, minX
	}
	minY, maxY := c.rubberStart.Y, cur.Y
	if maxY < minY {
		minY, maxY = maxY, minY
	}
	if c.selectionRect != nil {
		c.selectionRect.Show()
		c.selectionRect.Move(d.modelToView(fyne.NewPos(minX, minY)))
		c.selectionRect.Resize(d.modelToViewSize(fyne.NewSize(maxX-minX, maxY-minY)))
	}
	var nodes []*model.WidgetNode
	for _, r := range d.roots {
		s := d.effectiveRootSize(r)
		if r.X < maxX && r.X+s.Width > minX && r.Y < maxY && r.Y+s.Height > minY {
			nodes = append(nodes, r)
		}
	}
	c.rubberNodes = nodes
	if len(nodes) > 0 {
		c.rubberPrimary = nodes[0]
	} else {
		c.rubberPrimary = nil
	}
	d.applySelection(nodes, c.rubberPrimary, false)
}

// DragEnd finishes rubber-band selection.
func (c *DesignCanvas) DragEnd() {
	if c.d == nil || !c.rubberActive {
		return
	}
	c.rubberActive = false
	if c.selectionRect != nil {
		c.selectionRect.Hide()
	}
	if c.rubberMoved {
		c.d.applySelection(c.rubberNodes, c.rubberPrimary, true)
	} else {
		c.d.rebuildInspector()
	}
	c.rubberMoved = false
	c.rubberNodes = nil
	c.rubberPrimary = nil
}

func (c *DesignCanvas) entryFor(n *model.WidgetNode) *canvasEntry {
	for _, e := range c.entries {
		if e.node == n {
			return e
		}
	}
	return nil
}

// rebuild recreates all widget objects from the model, preserving positions.
func (c *DesignCanvas) rebuild() {
	if c.box == nil {
		return
	}
	c.entries = nil
	c.box.Objects = nil
	if c.d != nil {
		if c.d.objects == nil {
			c.d.objects = map[*model.WidgetNode]fyne.CanvasObject{}
		} else {
			for k := range c.d.objects {
				delete(c.d.objects, k)
			}
		}
	}
	for _, n := range c.d.roots {
		obj := buildObjectFor(c.d, n, true)
		w := newDragWrapper(c.d, n, obj)
		if c.d != nil {
			c.d.objects[n] = w
		}
		c.entries = append(c.entries, &canvasEntry{wrap: w, node: n})
		c.box.Add(w)
		size := obj.MinSize()
		if n.W > 0 {
			size.Width = n.W
		}
		if n.H > 0 {
			size.Height = n.H
		}
		w.Move(c.d.modelToView(fyne.NewPos(n.X, n.Y)))
		w.Resize(c.d.modelToViewSize(size))
	}
	if c.d != nil && c.d.ghost != nil {
		c.box.Add(c.d.ghost)
	}
	c.box.Refresh()
	c.Refresh()
}

// refreshSelection updates selection/drop outlines without rebuilding objects.
func (c *DesignCanvas) refreshSelection() {
	if c.d == nil {
		return
	}
	for _, obj := range c.d.objects {
		canvas.Refresh(obj)
	}
	for _, e := range c.entries {
		e.wrap.Refresh()
	}
}

// --- drag wrapper (top-level widgets) ----------------------------------------

type dragWrapper struct {
	widget.BaseWidget

	d              *Designer
	node           *model.WidgetNode
	inner          fyne.CanvasObject
	border         *canvas.Rectangle
	catcher        *eventCatcher
	handles        map[resizeHandleKind]*resizeHandle
	historyStarted bool
	dragStarts     map[*model.WidgetNode]fyne.Position
}

var _ fyne.Draggable = (*dragWrapper)(nil)
var _ fyne.Tappable = (*dragWrapper)(nil)

func newDragWrapper(d *Designer, n *model.WidgetNode, inner fyne.CanvasObject) *dragWrapper {
	w := &dragWrapper{d: d, node: n, inner: inner, handles: map[resizeHandleKind]*resizeHandle{}}
	w.ExtendBaseWidget(w)
	return w
}

func (w *dragWrapper) shouldCaptureInner() bool {
	if w.node == nil {
		return true
	}
	switch w.node.Type {
	case model.TypeVBox, model.TypeHBox, model.TypeGrid, model.TypeCenter, model.TypeCard,
		model.TypeGroup, model.TypeTabs, model.TypeAccordion, model.TypeForm:
		return false // nested catchers inside handle their own events
	}
	return true
}

func (w *dragWrapper) CreateRenderer() fyne.WidgetRenderer {
	w.border = canvas.NewRectangle(nil)
	w.border.StrokeWidth = 2
	objects := []fyne.CanvasObject{w.inner, w.border}
	if w.shouldCaptureInner() {
		w.catcher = newEventCatcher(w)
		objects = append(objects, w.catcher)
	}
	if w.handles == nil {
		w.handles = map[resizeHandleKind]*resizeHandle{}
	}
	for _, kind := range []resizeHandleKind{handleNW, handleN, handleNE, handleE, handleSE, handleS, handleSW, handleW} {
		h := newResizeHandle(w, kind)
		w.handles[kind] = h
		h.Hide()
		objects = append(objects, h)
	}
	return &dragWrapperRenderer{w: w, objects: objects}
}

type dragWrapperRenderer struct {
	w       *dragWrapper
	objects []fyne.CanvasObject
}

func (r *dragWrapperRenderer) Layout(size fyne.Size) {
	r.w.inner.Resize(size)
	r.w.inner.Move(fyne.NewPos(0, 0))
	r.w.border.Resize(size)
	if r.w.catcher != nil {
		r.w.catcher.Resize(size)
		r.w.catcher.Move(fyne.NewPos(0, 0))
	}
	hs := float32(14)
	place := func(kind resizeHandleKind, x, y float32) {
		if h := r.w.handles[kind]; h != nil {
			h.Move(fyne.NewPos(x, y))
			h.Resize(fyne.NewSize(hs, hs))
		}
	}
	place(handleNW, -hs/2, -hs/2)
	place(handleN, size.Width/2-hs/2, -hs/2)
	place(handleNE, size.Width-hs/2, -hs/2)
	place(handleE, size.Width-hs/2, size.Height/2-hs/2)
	place(handleSE, size.Width-hs/2, size.Height-hs/2)
	place(handleS, size.Width/2-hs/2, size.Height-hs/2)
	place(handleSW, -hs/2, size.Height-hs/2)
	place(handleW, -hs/2, size.Height/2-hs/2)
}

func (r *dragWrapperRenderer) MinSize() fyne.Size { return r.w.inner.MinSize() }
func (r *dragWrapperRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}
func (r *dragWrapperRenderer) Refresh() {
	d := r.w.d
	selected := d != nil && d.isSelectedNode(r.w.node)
	if selected {
		r.w.border.StrokeColor = theme.Color(theme.ColorNamePrimary)
	} else if d != nil && d.dropTarget == r.w.node {
		r.w.border.StrokeColor = theme.Color(theme.ColorNameSuccess)
	} else {
		r.w.border.StrokeColor = nil
	}
	primary := d != nil && d.selected == r.w.node
	for _, h := range r.w.handles {
		if primary {
			h.Show()
		} else {
			h.Hide()
		}
	}
	canvas.Refresh(r.w.inner)
}
func (r *dragWrapperRenderer) Destroy() {}

func (w *dragWrapper) interactionObject() fyne.CanvasObject { return w.inner }
func (w *dragWrapper) interactionTapped(_ *fyne.PointEvent) {
	if w.d == nil || w.node == nil {
		return
	}
	if len(w.d.selectedNodes) > 1 && w.d.isSelectedNode(w.node) {
		return
	}
	w.d.setSelected(w.node)
}
func (w *dragWrapper) interactionDragged(e *fyne.DragEvent) { w.dragMove(e) }
func (w *dragWrapper) interactionDragEnd()                  { w.finishDragInteraction() }

// Tapped selects the wrapped widget.
func (w *dragWrapper) Tapped(e *fyne.PointEvent) { w.interactionTapped(e) }

// DoubleTapped enters the first child of a container, else selects the parent.
func (w *dragWrapper) DoubleTapped(_ *fyne.PointEvent) {
	if w.d == nil || w.node == nil {
		return
	}
	if len(w.node.Children) > 0 {
		w.d.setSelected(w.node.Children[0])
		return
	}
	w.d.setSelected(w.node)
}

// Dragged moves the widget (and any other selected roots) with snapping.
func (w *dragWrapper) Dragged(e *fyne.DragEvent) { w.dragMove(e) }

func (w *dragWrapper) dragMove(e *fyne.DragEvent) {
	if w.node == nil || w.d == nil || w.node.Bool("locked", false) {
		return
	}
	d := w.d
	if !w.historyStarted {
		d.pushHistory("Move widget")
		w.historyStarted = true
		w.dragStarts = map[*model.WidgetNode]fyne.Position{}
		if !d.isSelectedNode(w.node) {
			d.setSelected(w.node)
		}
		for _, n := range d.selectedRootNodes() {
			w.dragStarts[n] = fyne.NewPos(n.X, n.Y)
		}
	}
	z := d.viewZoom()
	deltaModel := fyne.NewPos(e.Dragged.DX/z, e.Dragged.DY/z)
	oldPos := fyne.NewPos(w.node.X, w.node.Y)
	candidate := fyne.NewPos(oldPos.X+deltaModel.X, oldPos.Y+deltaModel.Y)
	eff := d.effectiveRootSize(w.node)
	snapped, gx, gy := d.snapPosition(w.node, candidate, eff)
	actual := fyne.NewPos(snapped.X-oldPos.X, snapped.Y-oldPos.Y)
	w.node.X, w.node.Y = snapped.X, snapped.Y

	// Move other selected roots by the same snapped delta.
	for _, other := range d.selectedRootNodes() {
		if other == w.node || other.Bool("locked", false) {
			continue
		}
		other.X += actual.X
		other.Y += actual.Y
		if entry := d.canvas.entryFor(other); entry != nil {
			entry.wrap.Move(d.modelToView(fyne.NewPos(other.X, other.Y)))
		}
	}
	w.Move(d.modelToView(fyne.NewPos(w.node.X, w.node.Y)))
	d.showSnapGuides(gx, gy)

	abs := absolutePositionSafe(w)
	center := fyne.NewPos(abs.X+w.Size().Width/2, abs.Y+w.Size().Height/2)
	d.setDropTarget(d.findDropTarget(center, w.node))
}

// DragEnd finishes the move (drop-into-container handling included).
func (w *dragWrapper) DragEnd() { w.finishDragInteraction() }

// --- live object builder -----------------------------------------------------

// buildObject creates the live Fyne widget for a model node (no designer wrappers).
func buildObject(n *model.WidgetNode) fyne.CanvasObject {
	return buildObjectFor(nil, n, false)
}

// buildObjectTracked builds a preview object like buildObject but records
// every built node object in the given map (used to wire preview events).
func buildObjectTracked(n *model.WidgetNode, objects map[*model.WidgetNode]fyne.CanvasObject) fyne.CanvasObject {
	return buildObjectForCtx(nil, objects, n, false)
}

// buildObjectFor creates the live widget. When d is non-nil, nested nodes are
// wrapped in selectWrappers (click/drag selection) and registered in d.objects.
func buildObjectFor(d *Designer, n *model.WidgetNode, isRoot bool) fyne.CanvasObject {
	return buildObjectForCtx(d, nil, n, isRoot)
}

func buildObjectForCtx(d *Designer, tracked map[*model.WidgetNode]fyne.CanvasObject, n *model.WidgetNode, isRoot bool) fyne.CanvasObject {
	if n == nil {
		return widget.NewLabel("")
	}
	child := func(c *model.WidgetNode) fyne.CanvasObject { return buildObjectForCtx(d, tracked, c, false) }
	children := func() []fyne.CanvasObject {
		out := make([]fyne.CanvasObject, 0, len(n.Children))
		for _, ch := range n.Children {
			out = append(out, child(ch))
		}
		return out
	}

	var obj fyne.CanvasObject
	switch n.Type {
	case model.TypeVBox:
		obj = container.NewVBox(children()...)
	case model.TypeHBox:
		obj = container.NewHBox(children()...)
	case model.TypeGrid:
		cols := n.Int("columns", 2)
		if cols < 1 {
			cols = 1
		}
		obj = container.New(layout.NewGridLayout(cols), children()...)
	case model.TypeCenter:
		if len(n.Children) == 1 {
			obj = container.New(layout.NewCenterLayout(), child(n.Children[0]))
		} else if len(n.Children) > 1 {
			// Multiple children are auto-wrapped in a VBox (grouped picker style).
			obj = container.New(layout.NewCenterLayout(), container.NewVBox(children()...))
		} else {
			obj = container.New(layout.NewCenterLayout())
		}
	case model.TypeCard:
		var content fyne.CanvasObject
		if len(n.Children) == 1 {
			content = child(n.Children[0])
		} else if len(n.Children) > 1 {
			content = container.NewVBox(children()...)
		}
		obj = widget.NewCard(n.Text, n.String("subtitle", ""), content)
	case model.TypeGroup:
		objs := []fyne.CanvasObject{widget.NewLabel(n.Text)}
		objs = append(objs, children()...)
		obj = container.NewVBox(objs...)
	case model.TypeTabs:
		var items []*container.TabItem
		for i, ch := range n.Children {
			items = append(items, container.NewTabItem(childTitle(ch, i, "Tab"), child(ch)))
		}
		if len(items) == 0 {
			items = append(items, container.NewTabItem("Tab 1", widget.NewLabel("Tab 1")))
		}
		tabs := container.NewAppTabs(items...)
		switch n.String("location", "Top") {
		case "Bottom":
			tabs.SetTabLocation(container.TabLocationBottom)
		case "Leading":
			tabs.SetTabLocation(container.TabLocationLeading)
		case "Trailing":
			tabs.SetTabLocation(container.TabLocationTrailing)
		default:
			tabs.SetTabLocation(container.TabLocationTop)
		}
		obj = tabs
	case model.TypeAccordion:
		var items []*widget.AccordionItem
		for i, ch := range n.Children {
			items = append(items, widget.NewAccordionItem(childTitle(ch, i, "Section"), child(ch)))
		}
		if len(items) == 0 {
			items = append(items, widget.NewAccordionItem("Section 1", widget.NewLabel("Section 1")))
		}
		acc := widget.NewAccordion(items...)
		acc.MultiOpen = n.Bool("multiOpen", false)
		obj = acc
	case model.TypeForm:
		var items []*widget.FormItem
		for _, ch := range n.Children {
			label := ch.Name
			if label == "" {
				label = ch.Text
			}
			if label == "" {
				label = string(ch.Type)
			}
			items = append(items, widget.NewFormItem(label, child(ch)))
		}
		if len(items) == 0 {
			items = append(items, widget.NewFormItem("Name", widget.NewEntry()))
		}
		obj = widget.NewForm(items...)
	case model.TypeList:
		opts := splitCSV(n.String("options", "Item A,Item B,Item C"))
		list := widget.NewList(
			func() int { return len(opts) },
			func() fyne.CanvasObject { return widget.NewLabel("") },
			func(i widget.ListItemID, o fyne.CanvasObject) {
				if int(i) < len(opts) {
					o.(*widget.Label).SetText(opts[i])
				}
			},
		)
		list.OnSelected = func(widget.ListItemID) {}
		obj = list
	case model.TypeTable:
		rows, cols := n.Int("rows", 4), n.Int("cols", 3)
		if rows < 1 {
			rows = 1
		}
		if cols < 1 {
			cols = 1
		}
		update := func(id widget.TableCellID, o fyne.CanvasObject) {
			o.(*widget.Label).SetText(fmt.Sprintf("R%d C%d", id.Row+1, id.Col+1))
		}
		create := func() fyne.CanvasObject { return widget.NewLabel("") }
		length := func() (int, int) { return rows, cols }
		if n.Bool("headers", false) {
			obj = widget.NewTableWithHeaders(length, create, update)
		} else {
			obj = widget.NewTable(length, create, update)
		}
	case model.TypeTree:
		obj = widget.NewTreeWithStrings(treeData(n))
	default:
		spec := model.Spec(n.Type)
		if spec.Create != nil {
			obj = spec.Create(n)
		} else if n.IsContainer() {
			obj = container.NewVBox(children()...)
		} else {
			obj = widget.NewLabel(string(n.Type))
		}
	}

	if n.Bool("disabled", false) && canDisableNode(n) {
		if dis, ok := obj.(fyne.Disableable); ok {
			dis.Disable()
		}
	}
	if !isRoot && n.W > 0 && n.H > 0 && n.Type != model.TypeSpacer {
		obj = container.NewGridWrap(fyne.NewSize(n.W, n.H), obj)
	}
	if n.Bool("hidden", false) {
		obj.Hide()
	}

	if d != nil {
		if d.objects == nil {
			d.objects = map[*model.WidgetNode]fyne.CanvasObject{}
		}
		if isRoot {
			d.objects[n] = obj
			return obj
		}
		wrapped := newSelectWrapper(d, n, obj)
		d.objects[n] = wrapped
		return wrapped
	}
	if tracked != nil {
		tracked[n] = obj
	}
	return obj
}

func childTitle(ch *model.WidgetNode, idx int, prefix string) string {
	if ch.Name != "" {
		return ch.Name
	}
	if ch.Text != "" {
		return ch.Text
	}
	return fmt.Sprintf("%s %d", prefix, idx+1)
}

// treeKey is the unique-ish display key for a tree node.
func treeKey(n *model.WidgetNode) string {
	if n.Name != "" {
		return n.Name
	}
	if n.Text != "" {
		return n.Text
	}
	return string(n.Type) + "-" + n.ID
}

// treeData builds the string map consumed by widget.NewTreeWithStrings:
// root "" maps to top-level keys, branch keys map to their children (1 level).
func treeData(n *model.WidgetNode) map[string][]string {
	data := map[string][]string{}
	var build func(children []*model.WidgetNode) []string
	build = func(children []*model.WidgetNode) []string {
		var keys []string
		for _, ch := range children {
			k := treeKey(ch)
			keys = append(keys, k)
			if len(ch.Children) > 0 {
				data[k] = build(ch.Children)
			}
		}
		return keys
	}
	roots := build(n.Children)
	if len(roots) == 0 {
		roots = splitCSV(n.String("options", "Fruits,Vegetables,Drinks"))
	}
	data[""] = roots
	return data
}
