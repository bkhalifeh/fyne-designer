package designer

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// --- zoom / surface --------------------------------------------------------

func (d *Designer) viewZoom() float32 {
	if d.zoom <= 0 {
		return 1
	}
	return d.zoom
}

func (d *Designer) surfaceSize() fyne.Size {
	w, h := d.surfaceW, d.surfaceH
	if w <= 0 {
		w = 1100
	}
	if h <= 0 {
		h = 760
	}
	return fyne.NewSize(w, h)
}

func (d *Designer) modelToView(p fyne.Position) fyne.Position {
	z := d.viewZoom()
	return fyne.NewPos(p.X*z, p.Y*z)
}

func (d *Designer) modelToViewSize(s fyne.Size) fyne.Size {
	z := d.viewZoom()
	return fyne.NewSize(s.Width*z, s.Height*z)
}

func (d *Designer) viewToModel(p fyne.Position) fyne.Position {
	z := d.viewZoom()
	return fyne.NewPos(p.X/z, p.Y/z)
}

func (d *Designer) viewToModelSize(s fyne.Size) fyne.Size {
	z := d.viewZoom()
	return fyne.NewSize(s.Width/z, s.Height/z)
}

func absolutePositionSafe(obj fyne.CanvasObject) (pos fyne.Position) {
	defer func() {
		if recover() != nil {
			pos = fyne.NewPos(0, 0)
		}
	}()
	app := currentAppSafe()
	if app == nil || obj == nil {
		return fyne.NewPos(0, 0)
	}
	return app.Driver().AbsolutePositionForObject(obj)
}

func (d *Designer) absoluteToModel(abs fyne.Position) fyne.Position {
	canvasAbs := absolutePositionSafe(d.canvas)
	return d.viewToModel(fyne.NewPos(abs.X-canvasAbs.X, abs.Y-canvasAbs.Y))
}

func (d *Designer) setZoom(z float32) {
	if z < 0.4 {
		z = 0.4
	}
	if z > 2.5 {
		z = 2.5
	}
	if math.Abs(float64(z-d.viewZoom())) < 0.001 {
		return
	}
	d.zoom = z
	if d.canvas != nil {
		d.canvas.invalidateRulers()
		d.canvas.rebuild()
	}
	d.updateStatus()
}

func (d *Designer) fitCanvasToView() {
	surf := d.surfaceSize()
	avail := fyne.NewSize(700, 500)
	if d.canvasScroll != nil && d.canvasScroll.Size().Width > 0 {
		avail = d.canvasScroll.Size()
	} else if d.win != nil {
		cs := d.win.Canvas().Size()
		avail = fyne.NewSize(float32(math.Max(float64(cs.Width-560), 320)), float32(math.Max(float64(cs.Height-180), 260)))
	}
	z := float32(math.Min(float64(avail.Width/surf.Width), float64(avail.Height/surf.Height)))
	d.setZoom(z)
}

func (d *Designer) applySurface(name string, w, h float32) {
	if w <= 0 || h <= 0 {
		return
	}
	d.deviceName = name
	d.surfaceW, d.surfaceH = w, h
	if d.canvas != nil {
		d.canvas.invalidateRulers()
		d.canvas.rebuild()
	}
	d.updateStatus()
}

func devicePresets() []struct {
	Name string
	W, H float32
} {
	return []struct {
		Name string
		W, H float32
	}{
		{"Desktop", 1100, 760},
		{"Large Desktop", 1500, 950},
		{"Tablet", 900, 650},
		{"Phone", 430, 800},
	}
}

// --- snapping / guides -----------------------------------------------------

func (d *Designer) gridSnap(v float32) float32 {
	if !d.snapEnabled {
		return v
	}
	g := d.gridSize
	if g <= 0 {
		g = 5
	}
	return float32(math.Round(float64(v/g)) * float64(g))
}

func (d *Designer) effectiveRootSize(n *model.WidgetNode) fyne.Size {
	if n == nil {
		return fyne.NewSize(0, 0)
	}
	if obj := d.objects[n]; obj != nil && obj.Size().Width > 0 && obj.Size().Height > 0 {
		return d.viewToModelSize(obj.Size())
	}
	s := buildObject(n).MinSize()
	if n.W > 0 {
		s.Width = n.W
	}
	if n.H > 0 {
		s.Height = n.H
	}
	return s
}

func (d *Designer) snapPoint(pos fyne.Position, size fyne.Size, exclude *model.WidgetNode) (fyne.Position, *float32, *float32) {
	return d.snapFor(pos, size, exclude)
}

func (d *Designer) snapPosition(n *model.WidgetNode, pos fyne.Position, size fyne.Size) (fyne.Position, *float32, *float32) {
	return d.snapFor(pos, size, n)
}

// snapFor grid-snaps, then tries alignment snapping against other roots,
// the canvas edges/center, and 10px margins. Returned guide coordinates are
// in model units (nil when no alignment guide applies).
func (d *Designer) snapFor(pos fyne.Position, size fyne.Size, exclude *model.WidgetNode) (fyne.Position, *float32, *float32) {
	out := fyne.NewPos(d.gridSnap(pos.X), d.gridSnap(pos.Y))
	if !d.snapEnabled {
		return out, nil, nil
	}
	const threshold float32 = 6
	surf := d.surfaceSize()

	type cand struct {
		at    float32 // candidate position value
		guide float32
	}
	bestFor := func(current float32, candidates []cand) (float32, *float32) {
		bestDist := threshold
		var best *cand
		for i := range candidates {
			dist := float32(math.Abs(float64(candidates[i].at - current)))
			if dist <= bestDist {
				bestDist = dist
				best = &candidates[i]
			}
		}
		if best == nil {
			return current, nil
		}
		g := best.guide
		return best.at, &g
	}

	// X candidates: align left/center/right to targets.
	var xCands []cand
	yCands := []cand{}
	addX := func(target float32) {
		xCands = append(xCands,
			cand{at: target, guide: target},
			cand{at: target - size.Width/2, guide: target},
			cand{at: target - size.Width, guide: target},
		)
	}
	addY := func(target float32) {
		yCands = append(yCands,
			cand{at: target, guide: target},
			cand{at: target - size.Height/2, guide: target},
			cand{at: target - size.Height, guide: target},
		)
	}
	for _, r := range d.roots {
		if r == exclude {
			continue
		}
		rs := d.effectiveRootSize(r)
		addX(r.X)
		addX(r.X + rs.Width/2)
		addX(r.X + rs.Width)
		addY(r.Y)
		addY(r.Y + rs.Height/2)
		addY(r.Y + rs.Height)
	}
	// Canvas specials.
	addX(0)
	addX(surf.Width / 2)
	addX(surf.Width)
	xCands = append(xCands, cand{at: 10, guide: 10}, cand{at: surf.Width - 10 - size.Width, guide: surf.Width - 10})
	addY(0)
	addY(surf.Height / 2)
	addY(surf.Height)
	yCands = append(yCands, cand{at: 10, guide: 10}, cand{at: surf.Height - 10 - size.Height, guide: surf.Height - 10})

	nx, gx := bestFor(out.X, xCands)
	ny, gy := bestFor(out.Y, yCands)
	return fyne.NewPos(nx, ny), gx, gy
}

func (d *Designer) showSnapGuides(gx, gy *float32) {
	if d.canvas == nil {
		return
	}
	if !d.showGuides || !d.snapEnabled {
		d.canvas.hideSnapGuides()
		return
	}
	d.canvas.showSnapGuides(gx, gy)
}

// --- nudge -----------------------------------------------------------------

func (d *Designer) nudgeSelected(dx, dy float32) {
	roots := d.selectedRootNodes()
	if len(roots) == 0 {
		return
	}
	d.pushHistory("Nudge widgets")
	for _, n := range roots {
		if n.Bool("locked", false) {
			continue
		}
		n.X += dx
		n.Y += dy
		if e := d.canvas.entryFor(n); e != nil {
			e.wrap.Move(d.modelToView(fyne.NewPos(n.X, n.Y)))
		}
	}
	d.rebuildInspector()
	d.updateStatus()
}

func (d *Designer) selectedRootNodes() []*model.WidgetNode {
	var out []*model.WidgetNode
	for _, n := range d.selectionNodes() {
		if d.isRoot(n) {
			out = append(out, n)
		}
	}
	return out
}

// --- canvas settings dialog ------------------------------------------------

func (d *Designer) showCanvasSettings() {
	snapChk := widget.NewCheck("Snap to grid and alignments", func(bool) {})
	snapChk.SetChecked(d.snapEnabled)
	guidesChk := widget.NewCheck("Show snap guides", func(bool) {})
	guidesChk.SetChecked(d.showGuides)
	rulersChk := widget.NewCheck("Show rulers", func(bool) {})
	rulersChk.SetChecked(d.showRulers)

	gridEntry := widget.NewEntry()
	gridEntry.SetText(fmt.Sprintf("%g", d.gridSize))
	zoomEntry := widget.NewEntry()
	zoomEntry.SetText(fmt.Sprintf("%d", int(d.viewZoom()*100+0.5)))

	presetNames := []string{}
	for _, p := range devicePresets() {
		presetNames = append(presetNames, p.Name)
	}
	presetSel := widget.NewSelect(presetNames, nil)
	presetSel.SetSelected(d.deviceName)

	themeSel := widget.NewSelect([]string{"System", "Light", "Dark"}, nil)
	themeSel.SetSelected("System")

	var dlg dialog.Dialog
	applyBtn := widget.NewButtonWithIcon("Apply", theme.ConfirmIcon(), func() {
		d.snapEnabled = snapChk.Checked
		d.showGuides = guidesChk.Checked
		d.showRulers = rulersChk.Checked
		if f, err := strconv.ParseFloat(strings.TrimSpace(gridEntry.Text), 32); err == nil && f > 0 {
			d.gridSize = float32(f)
		}
		if p, err := strconv.Atoi(strings.TrimSpace(zoomEntry.Text)); err == nil && p > 0 {
			d.zoom = float32(p) / 100
		}
		for _, pr := range devicePresets() {
			if pr.Name == presetSel.Selected {
				d.deviceName, d.surfaceW, d.surfaceH = pr.Name, pr.W, pr.H
				break
			}
		}
		switch themeSel.Selected {
		case "Light":
			d.applyAppTheme(theme.LightTheme())
		case "Dark":
			d.applyAppTheme(theme.DarkTheme())
		case "System":
			d.applyAppTheme(theme.DefaultTheme())
		}
		if d.canvas != nil {
			d.canvas.invalidateRulers()
			d.canvas.rebuild()
		}
		d.updateStatus()
		if dlg != nil {
			dlg.Hide()
		}
	})
	dlg = dialog.NewCustom("Canvas Settings", "Cancel",
		container.NewVBox(
			boldLabel("Snapping"), snapChk, guidesChk,
			labeledRow("Grid size", gridEntry),
			widget.NewSeparator(),
			boldLabel("View"),
			labeledRow("Zoom %", zoomEntry),
			labeledRow("Device", presetSel),
			labeledRow("Rulers", rulersChk),
			widget.NewSeparator(),
			boldLabel("Preview theme"),
			themeSel,
			hintLabel("Light/Dark previews the whole designer using Fyne's built-in themes. Generated code inherits the theme of the app it runs in."),
			applyBtn,
		), d.win)
	dlg.Resize(fyne.NewSize(440, 520))
	dlg.Show()
}

func (d *Designer) applyAppTheme(th fyne.Theme) {
	defer func() { _ = recover() }()
	a := currentAppSafe()
	if a != nil {
		a.Settings().SetTheme(th)
	}
}

// showPreview opens the current design in its own window with real,
// interactive widgets (no designer wrappers or outlines).
func (d *Designer) showPreview() {
	app := currentAppSafe()
	if app == nil {
		dialog.ShowInformation("Preview", "No running app is available for preview.", d.win)
		return
	}
	objects := map[*model.WidgetNode]fyne.CanvasObject{}
	var content fyne.CanvasObject
	if len(d.roots) == 1 {
		content = buildObjectTracked(d.roots[0], objects)
	} else {
		box := container.NewWithoutLayout()
		for _, n := range d.roots {
			o := buildObjectTracked(n, objects)
			s := d.effectiveRootSize(n)
			o.Resize(s)
			o.Move(fyne.NewPos(n.X, n.Y))
			box.Add(o)
		}
		content = box
	}
	pw := app.NewWindow(d.winTitle + " — Preview")
	// Events work in the preview: configured actions (show dialog, hide
	// widget, set text, open URL, ...) fire like in the exported program.
	d.wirePreviewEvents(objects, pw)
	pw.SetContent(content)
	pw.Resize(fyne.NewSize(float32(d.winW), float32(d.winH)))
	pw.Show()
}
