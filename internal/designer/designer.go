// Package designer implements the visual Fyne UI designer window: palette,
// design canvas, properties inspector, hierarchy outline and Go code export.
package designer

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// Designer is the root object of the designer application window.
type Designer struct {
	win fyne.Window

	roots          []*model.WidgetNode
	selected       *model.WidgetNode
	selectedNodes  []*model.WidgetNode
	objects        map[*model.WidgetNode]fyne.CanvasObject
	dropTarget     *model.WidgetNode
	dragNode       *model.WidgetNode
	dragPointerAbs fyne.Position
	dragMoved      bool

	canvas          *DesignCanvas
	canvasScroll    *container.Scroll
	panels          *panelSplit
	rightSplit      *vPanelSplit
	inspectorBox    *fyne.Container
	inspectorScroll *container.Scroll
	inspectorSearch *widget.Entry
	inspectorFilter string
	outline         *widget.List
	flat            []flatEntry
	syncingOutline  bool
	status          *widget.Label
	zoomLabel       *widget.Label
	undoBtn         *widget.Button
	redoBtn         *widget.Button
	copyBtn         *widget.Button
	cutBtn          *widget.Button
	pasteBtn        *widget.Button

	winTitle   string
	winW       float64
	winH       float64
	fileName   string
	customCode string

	zoom         float32
	snapEnabled  bool
	showGuides   bool
	showRulers   bool
	gridSize     float32
	surfaceW     float32
	surfaceH     float32
	deviceName   string
	lightPreview bool

	clipboard          []byte
	clipboardSourceIDs []string
	ghost              fyne.CanvasObject
	dragType           model.WidgetType
	undoStack          []historyEntry
	redoStack          []historyEntry
	lastHistoryLabel   string
	lastHistoryTime    time.Time
	applyingHistory    bool
	suppressHistory    bool
	savedSnapshot      string
	dirty              bool
}

// NewDesigner builds the designer window contents (call Show to display).
func NewDesigner(win fyne.Window) *Designer {
	d := &Designer{
		win:         win,
		winTitle:    "My App",
		winW:        800,
		winH:        600,
		objects:     map[*model.WidgetNode]fyne.CanvasObject{},
		zoom:        1,
		snapEnabled: true,
		showGuides:  true,
		showRulers:  true,
		gridSize:    5,
		surfaceW:    1100,
		surfaceH:    760,
		deviceName:  "Desktop",
	}
	d.canvas = NewDesignCanvas(d)
	d.inspectorBox = container.NewVBox()
	d.inspectorScroll = container.NewScroll(d.inspectorBox)
	d.inspectorSearch = widget.NewEntry()
	d.inspectorSearch.SetPlaceHolder("Search properties…")
	d.inspectorSearch.OnChanged = func(s string) {
		d.inspectorFilter = strings.ToLower(strings.TrimSpace(s))
		// Rebuild only the property area; the search field itself lives outside
		// inspectorBox, so it keeps focus and text.
		d.rebuildInspector()
	}
	d.outline = d.buildOutline()
	d.status = widget.NewLabel("")
	d.zoomLabel = widget.NewLabel("100%")

	d.win.SetContent(d.buildLayout())
	d.registerShortcuts()
	d.installCloseIntercept()
	d.suppressHistory = true
	d.loadDemo()
	d.suppressHistory = false
	d.updateHistoryButtons()
	return d
}

func (d *Designer) buildLayout() fyne.CanvasObject {
	toolbar := container.NewVBox(d.buildToolbar(), d.buildViewToolbar())

	paletteScroll := container.NewScroll(d.buildPalette())

	outlinePanel := container.NewBorder(boldLabel("Outline"), nil, nil, nil, d.outline)
	inspectorPanel := container.NewBorder(d.inspectorSearch, nil, nil, nil, d.inspectorScroll)
	d.rightSplit = newVPanelSplit(inspectorPanel, outlinePanel, panelRightSplitDefault)
	d.rightSplit.onChange = d.persistPanelWidths

	d.canvasScroll = container.NewScroll(d.canvas)

	// Resizable side panels: palette (left) and inspector/outline (right)
	// are separated from the canvas by draggable dividers. A plain
	// Border would squeeze both panels to their (tiny) minimum widths.
	d.panels = newPanelSplit(paletteScroll, d.canvasScroll, d.rightSplit)
	d.panels.onChange = d.persistPanelWidths
	d.loadPanelWidths()
	return container.NewBorder(toolbar, d.status, nil, nil, d.panels)
}

func (d *Designer) buildToolbar() fyne.CanvasObject {
	newBtn := widget.NewButtonWithIcon("New", theme.ContentAddIcon(), func() { d.newProject() })
	openBtn := widget.NewButtonWithIcon("Open…", theme.FolderOpenIcon(), func() { d.openProject() })
	saveBtn := widget.NewButtonWithIcon("Save…", theme.DocumentSaveIcon(), func() { d.saveProject() })
	recentBtn := widget.NewButtonWithIcon("Recent", theme.HistoryIcon(), func() { d.showRecentProjects() })
	templatesBtn := widget.NewButtonWithIcon("Templates", theme.GridIcon(), func() { d.showTemplates() })
	recoverBtn := widget.NewButtonWithIcon("Recover", theme.ViewRefreshIcon(), func() { d.restoreRecovery() })

	exportBtn := widget.NewButtonWithIcon("Export Go Code", theme.DocumentIcon(), func() { d.exportCode() })
	exportBtn.Importance = widget.HighImportance

	left := container.NewHBox(newBtn, openBtn, saveBtn, recentBtn, templatesBtn, recoverBtn)
	return container.NewBorder(nil, nil, left, exportBtn, widget.NewLabel(""))
}

func (d *Designer) buildViewToolbar() fyne.CanvasObject {
	d.undoBtn = widget.NewButtonWithIcon("", theme.ContentUndoIcon(), func() { d.undo() })
	d.redoBtn = widget.NewButtonWithIcon("", theme.ContentRedoIcon(), func() { d.redo() })
	d.copyBtn = widget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() { d.copySelected() })
	d.cutBtn = widget.NewButtonWithIcon("", theme.ContentCutIcon(), func() { d.cutSelected() })
	d.pasteBtn = widget.NewButtonWithIcon("", theme.ContentPasteIcon(), func() { d.pasteClipboard() })
	selectAllBtn := widget.NewButtonWithIcon("Select All", theme.CheckButtonIcon(), func() { d.selectAllRoots() })
	zoomOutBtn := widget.NewButtonWithIcon("", theme.ZoomOutIcon(), func() { d.setZoom(d.viewZoom() - 0.1) })
	zoomInBtn := widget.NewButtonWithIcon("", theme.ZoomInIcon(), func() { d.setZoom(d.viewZoom() + 0.1) })
	fitBtn := widget.NewButtonWithIcon("Fit", theme.ViewFullScreenIcon(), func() { d.fitCanvasToView() })
	settingsBtn := widget.NewButtonWithIcon("Canvas Settings", theme.SettingsIcon(), func() { d.showCanvasSettings() })
	previewRunBtn := widget.NewButtonWithIcon("Preview", theme.MediaPlayIcon(), func() { d.showPreview() })

	return container.NewHBox(
		d.undoBtn, d.redoBtn, widget.NewSeparator(), d.copyBtn, d.cutBtn, d.pasteBtn, selectAllBtn,
		widget.NewSeparator(), zoomOutBtn, d.zoomLabel, zoomInBtn, fitBtn, settingsBtn, previewRunBtn,
	)
}

func (d *Designer) registerShortcuts() {
	c := d.win.Canvas()
	add := func(sc fyne.Shortcut, fn func()) {
		c.AddShortcut(sc, func(fyne.Shortcut) { fn() })
	}
	notTyping := func(fn func()) func() {
		return func() {
			if !d.isTyping() {
				fn()
			}
		}
	}
	add(&desktop.CustomShortcut{KeyName: fyne.KeyDelete}, notTyping(func() { d.deleteSelected() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyBackspace}, notTyping(func() { d.deleteSelected() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyEscape}, notTyping(func() { d.setSelected(nil) }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyD, Modifier: fyne.KeyModifierControl}, func() { d.duplicateSelected() })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: fyne.KeyModifierControl}, func() { d.saveProject() })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierControl}, func() { d.undo() })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}, func() { d.redo() })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyY, Modifier: fyne.KeyModifierControl}, func() { d.redo() })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyC, Modifier: fyne.KeyModifierControl}, notTyping(func() { d.copySelected() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyX, Modifier: fyne.KeyModifierControl}, notTyping(func() { d.cutSelected() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyV, Modifier: fyne.KeyModifierControl}, notTyping(func() { d.pasteClipboard() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyA, Modifier: fyne.KeyModifierControl}, notTyping(func() { d.selectAllRoots() }))
	add(&desktop.CustomShortcut{KeyName: fyne.KeyE, Modifier: fyne.KeyModifierControl}, func() { d.exportCode() })

	moveBy := func(dx, dy float32) {
		notTyping(func() { d.nudgeSelected(dx, dy) })()
	}
	add(&desktop.CustomShortcut{KeyName: fyne.KeyLeft}, func() { moveBy(-1, 0) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyRight}, func() { moveBy(1, 0) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyUp}, func() { moveBy(0, -1) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyDown}, func() { moveBy(0, 1) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyLeft, Modifier: fyne.KeyModifierShift}, func() { moveBy(-10, 0) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyRight, Modifier: fyne.KeyModifierShift}, func() { moveBy(10, 0) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyUp, Modifier: fyne.KeyModifierShift}, func() { moveBy(0, -10) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyDown, Modifier: fyne.KeyModifierShift}, func() { moveBy(0, 10) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyPlus, Modifier: fyne.KeyModifierControl}, func() { d.setZoom(d.viewZoom() + 0.1) })
	add(&desktop.CustomShortcut{KeyName: fyne.KeyMinus, Modifier: fyne.KeyModifierControl}, func() { d.setZoom(d.viewZoom() - 0.1) })
	add(&desktop.CustomShortcut{KeyName: fyne.Key0, Modifier: fyne.KeyModifierControl}, func() { d.setZoom(1) })
}

func (d *Designer) isTyping() bool {
	_, ok := d.win.Canvas().Focused().(*widget.Entry)
	return ok
}

// --- selection -------------------------------------------------------------

func (d *Designer) isSelectedNode(n *model.WidgetNode) bool {
	for _, x := range d.selectedNodes {
		if x == n {
			return true
		}
	}
	return d.selected == n
}

func (d *Designer) selectionNodes() []*model.WidgetNode {
	if len(d.selectedNodes) > 0 {
		out := make([]*model.WidgetNode, len(d.selectedNodes))
		copy(out, d.selectedNodes)
		return out
	}
	if d.selected != nil {
		return []*model.WidgetNode{d.selected}
	}
	return nil
}

func (d *Designer) setSelected(n *model.WidgetNode) {
	if n == nil {
		d.applySelection(nil, nil, true)
		return
	}
	d.applySelection([]*model.WidgetNode{n}, n, true)
}

func (d *Designer) setSelectedNodes(nodes []*model.WidgetNode, primary *model.WidgetNode) {
	d.applySelection(nodes, primary, true)
}

func (d *Designer) applySelection(nodes []*model.WidgetNode, primary *model.WidgetNode, rebuildInspector bool) {
	d.selectedNodes = nil
	seen := map[*model.WidgetNode]bool{}
	for _, n := range nodes {
		if n != nil && !seen[n] {
			seen[n] = true
			d.selectedNodes = append(d.selectedNodes, n)
		}
	}
	switch {
	case primary != nil && seen[primary]:
		d.selected = primary
	case len(d.selectedNodes) > 0:
		d.selected = d.selectedNodes[0]
	default:
		d.selected = nil
		d.selectedNodes = nil
	}
	if d.canvas != nil {
		d.canvas.refreshSelection()
	}
	d.syncOutlineSelection()
	if rebuildInspector {
		d.rebuildInspector()
	}
	d.updateStatus()
	d.updateHistoryButtons()
}

func (d *Designer) updateStatus() {
	data := d.projectJSONBytes()
	d.dirty = d.savedSnapshot != "" && string(data) != d.savedSnapshot
	msg := fmt.Sprintf("%d widgets", countNodes(d.roots))
	switch {
	case len(d.selectedNodes) > 1:
		msg += fmt.Sprintf("   •   %d widgets selected", len(d.selectedNodes))
	case d.selected != nil:
		msg += "   •   Selected: " + displayName(d.selected)
	default:
		msg += "   •   Nothing selected"
	}
	msg += fmt.Sprintf("   •   Zoom %d%%   •   %s", int(d.viewZoom()*100+0.5), d.deviceName)
	if d.snapEnabled {
		msg += "   •   Snap on"
	}
	if d.dirty {
		msg += "   •   Unsaved changes"
	}
	if d.status != nil {
		d.status.SetText(msg)
	}
	if d.zoomLabel != nil {
		d.zoomLabel.SetText(fmt.Sprintf("%d%%", int(d.viewZoom()*100+0.5)))
	}
	d.saveRecoveryBytes(data)
}

func (d *Designer) installCloseIntercept() {
	if d.win == nil {
		return
	}
	closeWin := func() { d.win.Close() }
	d.win.SetCloseIntercept(func() {
		if !d.dirty {
			closeWin()
			return
		}
		dialog.ShowConfirm("Unsaved changes", "Close Fyne Designer without saving this project?", func(ok bool) {
			if ok {
				d.win.SetCloseIntercept(nil)
				closeWin()
			}
		}, d.win)
	})
}

func countNodes(nodes []*model.WidgetNode) int {
	n := 0
	for _, no := range nodes {
		n += 1 + countNodes(no.Children)
	}
	return n
}

// --- adding widgets --------------------------------------------------------

func (d *Designer) canHaveChildren(n *model.WidgetNode) bool {
	return d.canAcceptChildren(n, nil)
}

func (d *Designer) canAcceptChildren(n *model.WidgetNode, incoming *model.WidgetNode) bool {
	if n == nil {
		return false
	}
	if n.Bool("locked", false) {
		return false
	}
	switch n.Type {
	case model.TypeVBox, model.TypeHBox, model.TypeGrid, model.TypeGroup, model.TypeTabs, model.TypeAccordion, model.TypeForm,
		model.TypeCard, model.TypeCenter, model.TypeTree:
		// Card/Center accept multiple children too: extras are auto-wrapped
		// in a VBox when building the preview and generated code.
		return true
	}
	// Children of a Tree node are tree items; they may nest further.
	if d != nil {
		for p := d.parentOf(n); p != nil; p = d.parentOf(p) {
			if p.Type == model.TypeTree {
				return true
			}
		}
	}
	return false
}

func isSizedLeaf(t model.WidgetType) bool {
	switch t {
	case model.TypeRectangle, model.TypeCircle, model.TypeLine:
		return true
	}
	return false
}

func applyTypeDefaults(n *model.WidgetNode) {
	switch n.Type {
	case model.TypeGrid:
		n.SetInt("columns", 2)
	case model.TypeSlider:
		n.SetFloat("min", 0)
		n.SetFloat("max", 100)
		n.SetFloat("value", 50)
		n.SetFloat("step", 1)
		n.SetString("orientation", "Horizontal")
	case model.TypeProgress:
		n.SetFloat("value", 0.3)
		n.SetBool("infinite", false)
	case model.TypeRadio, model.TypeSelect:
		n.SetString("options", "Option A,Option B")
	case model.TypeList:
		n.SetString("options", "Item A,Item B,Item C")
	case model.TypeIcon:
		n.SetString("icon", "Home")
	case model.TypeEntry, model.TypePassword, model.TypeMultiline, model.TypeDateEntry:
		n.SetString("placeholder", "")
	case model.TypeButton:
		n.SetString("icon", "None")
		n.SetString("importance", "Medium")
		n.SetString("alignment", "Center")
		n.SetString("iconPlacement", "Leading")
	case model.TypeLabel:
		n.SetString("alignment", "Leading")
		n.SetString("wrap", "None")
		n.SetString("truncation", "Ellipsis")
		n.SetString("importance", "Medium")
	case model.TypeImage:
		n.SetString("source", "")
		n.SetString("fillMode", "Contain")
	case model.TypeHyperlink:
		n.SetString("url", "https://fyne.io")
	case model.TypeTabs:
		n.SetString("location", "Top")
	case model.TypeTable:
		n.SetInt("rows", 4)
		n.SetInt("cols", 3)
		n.SetBool("headers", false)
	case model.TypeRectangle, model.TypeCircle:
		n.SetString("fillColor", "Primary")
		n.SetString("strokeColor", "Transparent")
		n.SetFloat("strokeWidth", 0)
	case model.TypeLine:
		n.SetString("strokeColor", "Foreground")
		n.SetFloat("strokeWidth", 1)
		n.SetFloat("x1", 0)
		n.SetFloat("y1", 0)
		n.SetFloat("x2", 140)
		n.SetFloat("y2", 90)
	case model.TypeCanvasText:
		n.SetString("color", "Foreground")
		n.SetFloat("textSize", 16)
		n.SetString("alignment", "Leading")
	case model.TypeDialog:
		// Set-if-absent: loaded/demo projects may already carry values.
		if n.String("kind", "") == "" {
			n.SetString("kind", "Information")
		}
		if n.String("title", "") == "" {
			n.SetString("title", "Information")
		}
		if n.String("message", "") == "" {
			n.SetString("message", "Your message here.")
		}
	case model.TypeMainMenuBar:
		if n.String("menus", "") == "" {
			n.SetString("menus", "File: New, Open, Save\nEdit: Cut, Copy, Paste\nHelp: About")
		}
	case model.TypeMenu:
		if n.String("label", "") == "" {
			n.SetString("label", "Menu")
		}
		if n.String("items", "") == "" {
			n.SetString("items", "Item A\nItem B\n-\nItem C")
		}
	case model.TypeCustom:
		n.SetString("constructor", "")
	}
}

// addWidget creates a widget of the given type. If pos is nil the widget is
// added inside the selected container (if any) or cascaded on the canvas.
func (d *Designer) addWidget(t model.WidgetType, pos *fyne.Position) {
	d.pushHistory("Add widget")
	n := model.NewNode(t)
	n.Text = model.DefaultText(t)
	applyTypeDefaults(n)

	var parent *model.WidgetNode
	if pos == nil && len(d.selectedNodes) <= 1 && d.selected != nil && d.canAcceptChildren(d.selected, nil) {
		parent = d.selected
	}
	if pos != nil || parent == nil || isSizedLeaf(t) {
		if sz := model.DefaultSize(t); sz.Width > 0 {
			n.W, n.H = sz.Width, sz.Height
		}
	}

	switch {
	case pos != nil:
		n.X, n.Y = pos.X, pos.Y
		d.roots = append(d.roots, n)
	case parent != nil:
		parent.Children = append(parent.Children, n)
	default:
		n.X = float32(30 + (len(d.roots)*36)%360)
		n.Y = float32(30 + (len(d.roots)*44)%320)
		d.roots = append(d.roots, n)
	}

	d.canvas.rebuild()
	d.rebuildOutline()
	d.setSelected(n)
}

// --- palette drag & drop ---------------------------------------------------

func snap(v float32) float32 {
	f := float64(v)
	return float32(int(f/5.0+0.5) * 5)
}

// paletteDrag moves the drop ghost while dragging from the palette.
func (d *Designer) paletteDrag(t model.WidgetType, e *fyne.DragEvent) {
	d.dragType = t
	d.dragPointerAbs = e.AbsolutePosition
	modelPos := d.absoluteToModel(e.AbsolutePosition)
	modelPos = fyne.NewPos(modelPos.X-12, modelPos.Y-6)
	size := fyne.NewSize(160, 38)
	modelPos, _, _ = d.snapPoint(modelPos, size, nil)

	surf := d.surfaceSize()
	if modelPos.X < 0 || modelPos.Y < 0 || modelPos.X > surf.Width-30 || modelPos.Y > surf.Height-30 {
		d.removeGhost()
		d.canvas.hideSnapGuides()
		d.setDropTarget(nil)
		return
	}
	// Highlight the container under the ghost center, if any.
	centerModel := fyne.NewPos(modelPos.X+size.Width/2, modelPos.Y+size.Height/2)
	canvasAbs := absolutePositionSafe(d.canvas)
	centerAbs := fyne.NewPos(canvasAbs.X+d.modelToView(centerModel).X, canvasAbs.Y+d.modelToView(centerModel).Y)
	d.setDropTarget(d.findDropTarget(centerAbs, nil))

	if d.ghost == nil {
		d.ghost = makeGhost(t)
		d.canvas.box.Add(d.ghost)
	}
	d.ghost.Move(d.modelToView(modelPos))
	d.ghost.Resize(d.modelToViewSize(size))
	d.canvas.box.Refresh()
}

func (d *Designer) paletteDragEnd() {
	if d.ghost == nil {
		return
	}
	p := d.viewToModel(d.ghost.Position())
	t := d.dragType
	target := d.dropTarget
	abs := d.dragPointerAbs
	d.removeGhost()
	d.canvas.hideSnapGuides()
	d.setDropTarget(nil)
	d.addWidget(t, &p)
	// Dropping over a container inserts the new widget inside it.
	if target != nil && d.selected != nil {
		idx := d.insertionIndexForDrop(target, d.selected, abs)
		if d.reparentNode(d.selected, target, idx, true) {
			node := d.selected
			d.canvas.rebuild()
			d.rebuildOutline()
			d.setSelected(node)
		}
	}
}

func (d *Designer) removeGhost() {
	if d.ghost == nil || d.canvas == nil || d.canvas.box == nil {
		d.ghost = nil
		return
	}
	objs := make([]fyne.CanvasObject, 0, len(d.canvas.box.Objects))
	for _, o := range d.canvas.box.Objects {
		if o != d.ghost {
			objs = append(objs, o)
		}
	}
	d.canvas.box.Objects = objs
	d.canvas.box.Refresh()
	d.ghost = nil
}

func makeGhost(t model.WidgetType) fyne.CanvasObject {
	c := color.NRGBAModel.Convert(theme.Color(theme.ColorNamePrimary)).(color.NRGBA)
	c.A = 170
	bg := canvas.NewRectangle(c)
	bg.StrokeColor = theme.Color(theme.ColorNameForeground)
	bg.StrokeWidth = 1
	lbl := widget.NewLabelWithStyle(string(t), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	return container.NewStack(bg, lbl)
}

// --- tree operations -------------------------------------------------------

func (d *Designer) isRoot(target *model.WidgetNode) bool {
	for _, r := range d.roots {
		if r == target {
			return true
		}
	}
	return false
}

func removeFromChildren(nodes []*model.WidgetNode, target *model.WidgetNode) ([]*model.WidgetNode, bool) {
	out := make([]*model.WidgetNode, 0, len(nodes))
	removed := false
	for _, n := range nodes {
		if n == target {
			removed = true
			continue
		}
		if !removed {
			kids, did := removeFromChildren(n.Children, target)
			if did {
				n.Children = kids
				removed = true
			}
		}
		out = append(out, n)
	}
	return out, removed
}

func (d *Designer) deleteSelected() {
	targets := d.selectionNodes()
	if len(targets) == 0 {
		return
	}
	for _, t := range targets {
		if t.Bool("locked", false) {
			if d.status != nil {
				d.status.SetText("Unlock the widget before deleting it.")
			}
			return
		}
	}
	d.pushHistory("Delete widget")
	for _, target := range targets {
		if roots, removed := removeFromChildren(d.roots, target); removed {
			d.roots = roots
		}
	}
	d.selected = nil
	d.selectedNodes = nil
	d.canvas.rebuild()
	d.rebuildOutline()
	d.rebuildInspector()
	d.updateStatus()
	d.updateHistoryButtons()
}

func cloneNode(n *model.WidgetNode) *model.WidgetNode {
	data, err := json.Marshal(n)
	if err != nil {
		return nil
	}
	var c model.WidgetNode
	if err := json.Unmarshal(data, &c); err != nil {
		return nil
	}
	var walk func(x *model.WidgetNode)
	walk = func(x *model.WidgetNode) {
		x.ID = model.NewNode(x.Type).ID
		if x.Props == nil {
			x.Props = map[string]interface{}{}
		}
		x.SetBool("locked", false)
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(&c)
	return &c
}

func insertAfter(nodes []*model.WidgetNode, target, node *model.WidgetNode) ([]*model.WidgetNode, bool) {
	for i, n := range nodes {
		if n == target {
			out := make([]*model.WidgetNode, 0, len(nodes)+1)
			out = append(out, nodes[:i+1]...)
			out = append(out, node)
			out = append(out, nodes[i+1:]...)
			return out, true
		}
		if kids, ok := insertAfter(n.Children, target, node); ok {
			n.Children = kids
			return nodes, true
		}
	}
	return nodes, false
}

func (d *Designer) duplicateSelected() {
	targets := d.selectionNodes()
	if len(targets) == 0 {
		return
	}
	d.pushHistory("Duplicate widget")
	clonesByOrig := map[*model.WidgetNode]*model.WidgetNode{}
	var lastClone *model.WidgetNode
	for _, orig := range targets {
		clone := cloneNode(orig)
		if clone == nil {
			continue
		}
		clonesByOrig[orig] = clone
		lastClone = clone
		if d.isRoot(orig) {
			clone.X += 24
			clone.Y += 24
		}
		if out, ok := insertAfter(d.roots, orig, clone); ok {
			d.roots = out
		}
	}
	if lastClone == nil {
		return
	}
	d.canvas.rebuild()
	d.rebuildOutline()
	if c, ok := clonesByOrig[d.selected]; ok && c != nil {
		d.setSelected(c)
	} else {
		d.setSelected(lastClone)
	}
}

// --- project file (JSON) ---------------------------------------------------

type projectFile struct {
	Version    int                 `json:"version,omitempty"`
	Title      string              `json:"title"`
	Width      float64             `json:"width"`
	Height     float64             `json:"height"`
	CustomCode string              `json:"customCode,omitempty"`
	Nodes      []*model.WidgetNode `json:"nodes"`
}

const projectVersion = 2

func (d *Designer) project() projectFile {
	return projectFile{Version: projectVersion, Title: d.winTitle, Width: d.winW, Height: d.winH, CustomCode: d.customCode, Nodes: d.roots}
}

func (d *Designer) projectJSONBytes() []byte {
	data, err := json.Marshal(d.project())
	if err != nil {
		return nil
	}
	return data
}

func normalizeNodes(nodes []*model.WidgetNode) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.ID == "" {
			n.ID = model.NewNode(n.Type).ID
		}
		if n.Props == nil {
			n.Props = map[string]interface{}{}
		}
		applyTypeDefaults(n)
		normalizeNodes(n.Children)
	}
}

func (d *Designer) applyProject(p projectFile) {
	if p.Version == 0 {
		p.Version = 1 // migrated below by normalizeNodes/project()
	}
	d.roots = p.Nodes
	if d.roots == nil {
		d.roots = []*model.WidgetNode{}
	}
	normalizeNodes(d.roots)
	d.winTitle = p.Title
	if d.winTitle == "" {
		d.winTitle = "My App"
	}
	d.winW = p.Width
	if d.winW <= 0 {
		d.winW = 800
	}
	d.winH = p.Height
	if d.winH <= 0 {
		d.winH = 600
	}
	d.customCode = p.CustomCode
	seedIDs(d.roots)
	d.win.SetTitle("Fyne Designer — " + d.winTitle)
	d.selected = nil
	d.selectedNodes = nil
	d.objects = map[*model.WidgetNode]fyne.CanvasObject{}
	d.dropTarget = nil
	d.dragNode = nil
	d.canvas.rebuild()
	d.rebuildOutline()
	d.rebuildInspector()
	d.savedSnapshot = string(d.projectJSONBytes())
	d.dirty = false
	d.updateStatus()
	d.updateHistoryButtons()
}

// seedIDs makes model.NewNode avoid collisions with loaded ids ("n12" etc.).
func seedIDs(nodes []*model.WidgetNode) {
	max := 0
	var walk func(n *model.WidgetNode)
	walk = func(n *model.WidgetNode) {
		if n.Props == nil {
			n.Props = map[string]interface{}{}
		}
		if strings.HasPrefix(n.ID, "n") {
			if v, err := strconv.Atoi(n.ID[1:]); err == nil && v > max {
				max = v
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	model.SetIDSeed(max)
}

func (d *Designer) newProject() {
	d.pushHistory("New project")
	d.applyProject(projectFile{Title: "My App", Width: 800, Height: 600, Nodes: []*model.WidgetNode{}})
	d.fileName = ""
	d.win.SetTitle("Fyne Designer — My App")
}

func (d *Designer) saveProject() {
	dlg := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil || w == nil {
			return
		}
		defer w.Close()
		data, merr := json.MarshalIndent(d.project(), "", "  ")
		if merr != nil {
			dialog.ShowError(merr, d.win)
			return
		}
		if _, werr := w.Write(data); werr != nil {
			dialog.ShowError(werr, d.win)
			return
		}
		d.fileName = w.URI().Path()
		d.savedSnapshot = string(data)
		d.dirty = false
		d.addRecent(d.fileName)
		d.updateStatus()
		d.updateHistoryButtons()
		dialog.ShowInformation("Saved", "Project saved to:\n"+d.fileName, d.win)
	}, d.win)
	name := d.fileName
	if name == "" {
		name = "project.fyne.json"
	}
	dlg.SetFileName(name)
	dlg.Show()
}

func (d *Designer) openProject() {
	dlg := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		defer r.Close()
		data, rerr := io.ReadAll(r)
		if rerr != nil {
			dialog.ShowError(rerr, d.win)
			return
		}
		var p projectFile
		if jerr := json.Unmarshal(data, &p); jerr != nil {
			dialog.ShowError(fmt.Errorf("invalid project file: %w", jerr), d.win)
			return
		}
		d.pushHistory("Open project")
		d.applyProject(p)
		d.fileName = r.URI().Path()
		d.addRecent(d.fileName)
	}, d.win)
	dlg.Show()
}

// --- code export -----------------------------------------------------------

func (d *Designer) exportCode() {
	modeRadio := widget.NewRadioGroup([]string{"Complete program", "UI file only", "Program + handlers.go"}, nil)
	modeRadio.Horizontal = true
	modeRadio.SetSelected("Complete program")

	entry := widget.NewEntry()
	entry.MultiLine = true
	entry.Wrapping = fyne.TextWrapOff
	entry.TextStyle = fyne.TextStyle{Monospace: true}

	refreshCode := func() {
		switch modeRadio.Selected {
		case "UI file only":
			entry.SetText(d.generateExport(true))
		case "Program + handlers.go":
			ui, _ := GenerateCodeSplit(d.roots, float32(d.winW), float32(d.winH), d.winTitle, d.customCode)
			entry.SetText(ui)
		default:
			entry.SetText(d.generateExport(false))
		}
	}
	modeRadio.OnChanged = func(string) { refreshCode() }
	refreshCode()

	copyBtn := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() {
		fyne.CurrentApp().Clipboard().SetContent(entry.Text)
		dialog.ShowInformation("Copied", "Generated Go code copied to the clipboard.", d.win)
	})
	saveBtn := widget.NewButtonWithIcon("Save .go File…", theme.DocumentSaveIcon(), func() {
		code := entry.Text
		dlg := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
			if err != nil || w == nil {
				return
			}
			defer w.Close()
			if _, werr := w.Write([]byte(code)); werr != nil {
				dialog.ShowError(werr, d.win)
				return
			}
			msg := "Go source saved to:\n" + w.URI().Path()
			if modeRadio.Selected == "Program + handlers.go" {
				_, handlers := GenerateCodeSplit(d.roots, float32(d.winW), float32(d.winH), d.winTitle, d.customCode)
				dir := filepath.Dir(w.URI().Path())
				hpath := filepath.Join(dir, "handlers.go")
				if herr := os.WriteFile(hpath, []byte(handlers), 0644); herr != nil {
					dialog.ShowError(herr, d.win)
					return
				}
				msg += "\n\nHandlers saved to:\n" + hpath
			}
			dialog.ShowInformation("Saved", msg, d.win)
		}, d.win)
		if modeRadio.Selected == "UI file only" {
			dlg.SetFileName("ui.go")
		} else {
			dlg.SetFileName("main.go")
		}
		dlg.Show()
	})

	content := container.NewBorder(
		widget.NewLabel("Mode:"),
		container.NewVBox(modeRadio, container.NewHBox(copyBtn, saveBtn), widget.NewSeparator()),
		nil, nil, entry)
	dlg := dialog.NewCustom("Generated Fyne Go Code", "Close", content, d.win)
	dlg.Resize(fyne.NewSize(820, 620))
	dlg.Show()
}

func (d *Designer) generateExport(uiOnly bool) string {
	if uiOnly {
		return GenerateCodeMode(d.roots, float32(d.winW), float32(d.winH), d.winTitle, d.customCode, ExportUIFile)
	}
	return GenerateCodeForProject(d.roots, float32(d.winW), float32(d.winH), d.winTitle, d.customCode)
}

func (d *Designer) loadProjectPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	var p projectFile
	if err := json.Unmarshal(data, &p); err != nil {
		return fmt.Errorf("invalid project file: %w", err)
	}
	d.pushHistory("Open project")
	d.applyProject(p)
	d.fileName = path
	d.addRecent(path)
	return nil
}

// --- demo project ----------------------------------------------------------

func mkNode(t model.WidgetType, text string) *model.WidgetNode {
	n := model.NewNode(t)
	n.Text = text
	n.Props = map[string]interface{}{}
	return n
}

func put(n *model.WidgetNode, x, y, w, h float32) *model.WidgetNode {
	n.X, n.Y, n.W, n.H = x, y, w, h
	return n
}

func entryNode(placeholder string) *model.WidgetNode {
	n := mkNode(model.TypeEntry, "")
	n.SetString("placeholder", placeholder)
	return n
}

func checkNode(text string, checked bool) *model.WidgetNode {
	n := mkNode(model.TypeCheck, text)
	n.SetBool("checked", checked)
	return n
}

func iconNode(name string) *model.WidgetNode {
	n := mkNode(model.TypeIcon, "")
	n.SetString("icon", name)
	return n
}

func demoNodes() []*model.WidgetNode {
	welcome := put(mkNode(model.TypeVBox, ""), 30, 30, 400, 250)
	welcome.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Welcome to Fyne Designer!"),
		mkNode(model.TypeLabel, "This layout was built visually — try dragging things around."),
		entryNode("Your name…"),
		checkNode("Remember me", true),
		mkNode(model.TypeButton, "Say Hello"),
	}

	form := put(mkNode(model.TypeGrid, ""), 470, 30, 420, 170)
	form.SetInt("columns", 2)
	form.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Name:"),
		entryNode("e.g. Ada Lovelace"),
		mkNode(model.TypeLabel, "Role:"),
		entryNode("Engineer"),
		mkNode(model.TypeLabel, "Active:"),
		checkNode("", true),
	}

	card := put(mkNode(model.TypeCard, "Profile"), 470, 225, 420, 190)
	card.SetString("subtitle", "Designer preview")
	inner := mkNode(model.TypeVBox, "")
	inner.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Cards hold one child; extra children are auto-wrapped in a box."),
		mkNode(model.TypeButton, "OK"),
	}
	card.Children = []*model.WidgetNode{inner}

	bar := put(mkNode(model.TypeHBox, ""), 30, 460, 560, 90)
	prog := mkNode(model.TypeProgress, "")
	prog.SetFloat("value", 0.65)
	bar.Children = []*model.WidgetNode{
		mkNode(model.TypeButton, "Save"),
		mkNode(model.TypeButton, "Cancel"),
		iconNode("Settings"),
		iconNode("Home"),
		prog,
	}

	tip := put(mkNode(model.TypeLabel, "Tip: click a palette item to add it (or drag it onto the canvas), then edit properties on the right."), 30, 580, 0, 0)

	// Showcase event actions: typing your name updates the welcome label,
	// and Say Hello shows the greeting dialog.
	helloDialog := put(mkNode(model.TypeDialog, ""), 600, 435, 330, 200)
	helloDialog.Name = "helloDialog"
	helloDialog.SetString("kind", "Information")
	helloDialog.SetString("title", "Hello!")
	helloDialog.SetString("message", "Thanks for trying Fyne Designer!")
	nameEntry := welcome.Children[2]
	nameEntry.SetString("onChanged.action", "SetText")
	nameEntry.SetString("onChanged.target", welcome.Children[0].ID)
	nameEntry.SetString("onChanged.text", "Welcome, {value}!")
	helloButton := welcome.Children[4]
	helloButton.SetString("onTapped.action", "ShowDialog")
	helloButton.SetString("onTapped.target", helloDialog.ID)

	return []*model.WidgetNode{welcome, form, card, bar, tip, helloDialog}
}

func (d *Designer) loadDemo() {
	d.pushHistory("Load sample UI")
	d.applyProject(projectFile{
		Title:  "Fyne Designer Demo",
		Width:  900,
		Height: 640,
		Nodes:  demoNodes(),
	})
	d.fileName = ""
}
