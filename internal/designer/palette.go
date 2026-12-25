package designer

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// paletteItem is one clickable/draggable entry in the widget palette.
type paletteItem struct {
	widget.BaseWidget

	d        *Designer
	spec     model.WidgetSpec
	label    *widget.Label
	icon     *widget.Icon
	bg       *canvas.Rectangle
	dragging bool
	moved    bool
	hover    bool
}

var _ fyne.Draggable = (*paletteItem)(nil)
var _ fyne.Tappable = (*paletteItem)(nil)

func newPaletteItem(d *Designer, spec model.WidgetSpec) *paletteItem {
	p := &paletteItem{d: d, spec: spec}
	p.ExtendBaseWidget(p)
	return p
}

func (p *paletteItem) CreateRenderer() fyne.WidgetRenderer {
	p.bg = canvas.NewRectangle(nil)
	p.icon = widget.NewIcon(p.spec.Icon)
	p.label = widget.NewLabel(p.spec.Label)
	row := container.NewHBox(p.icon, p.label)
	return &paletteItemRenderer{p: p, row: row, objects: []fyne.CanvasObject{p.bg, row}}
}

type paletteItemRenderer struct {
	p       *paletteItem
	row     fyne.CanvasObject
	objects []fyne.CanvasObject
}

func (r *paletteItemRenderer) Layout(size fyne.Size) {
	r.p.bg.Resize(size)
	r.row.Resize(size)
	r.row.Move(fyne.NewPos(0, 0))
}

func (r *paletteItemRenderer) MinSize() fyne.Size {
	return fyne.NewSize(170, 34)
}
func (r *paletteItemRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *paletteItemRenderer) Refresh() {
	if r.p.hover {
		r.p.bg.FillColor = theme.Color(theme.ColorNameHover)
	} else {
		r.p.bg.FillColor = nil
	}
}
func (r *paletteItemRenderer) Destroy() {}

// hover is set by MouseMoved/MouseOut.
func (p *paletteItem) MouseMoved(_ *fyne.PointEvent) {
	p.hover = true
	p.Refresh()
}

func (p *paletteItem) MouseOut() {
	p.hover = false
	p.Refresh()
}

// Tapped adds the widget (unless the tap actually ended a drag).
func (p *paletteItem) Tapped(_ *fyne.PointEvent) {
	if p.moved {
		p.moved = false
		return
	}
	p.d.addWidget(p.spec.Type, nil)
}

// Dragged starts/continues a drag ghost over the design canvas.
func (p *paletteItem) Dragged(e *fyne.DragEvent) {
	p.dragging = true
	p.moved = true
	p.d.paletteDrag(p.spec.Type, e)
}

// DragEnd finishes the drag: drop the widget if over the canvas.
func (p *paletteItem) DragEnd() {
	p.dragging = false
	p.d.paletteDragEnd()
}

// buildPalette creates the left-hand widget palette.
func (d *Designer) buildPalette() fyne.CanvasObject {
	items := []fyne.CanvasObject{
		widget.NewLabelWithStyle("Widget Palette", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
	}

	lastCat := ""
	for _, t := range model.PaletteOrder {
		spec := model.Spec(t)
		if spec.Category != lastCat {
			lastCat = spec.Category
			items = append(items, widget.NewLabelWithStyle(spec.Category, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		}
		items = append(items, newPaletteItem(d, spec))
	}

	items = append(items,
		widget.NewSeparator(),
		widget.NewLabel("Click to add, or drag onto the canvas."),
	)

	return container.NewVBox(items...)
}
