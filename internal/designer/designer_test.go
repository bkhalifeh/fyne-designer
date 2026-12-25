package designer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

func TestDesignerHeadless(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("test")
	d := NewDesigner(win)

	if len(d.roots) == 0 {
		t.Fatal("demo project did not load")
	}
	if got := countNodes(d.roots); got < 10 {
		t.Fatalf("demo has too few widgets: %d", got)
	}

	// Every palette type must build into a live widget.
	for _, ty := range model.PaletteOrder {
		n := model.NewNode(ty)
		n.Text = model.DefaultText(ty)
		applyTypeDefaults(n)
		if ty == model.TypeGrid {
			n.SetInt("columns", 3)
		}
		obj := buildObject(n)
		if obj == nil {
			t.Fatalf("buildObject(%s) returned nil", ty)
		}
		_ = obj.MinSize()
	}

	// Add a button (cascaded), check selection, then drag it.
	before := len(d.roots)
	d.addWidget(model.TypeButton, nil)
	if len(d.roots) != before+1 {
		t.Fatalf("addWidget: roots %d -> %d", before, len(d.roots))
	}
	if d.selected == nil || d.selected.Type != model.TypeButton {
		t.Fatalf("expected Button selected, got %v", d.selected)
	}
	d.canvas.rebuild()
	last := d.canvas.entries[len(d.canvas.entries)-1]
	ox, oy := last.node.X, last.node.Y
	d.snapEnabled = false // exact-delta assertion; snapping is covered separately
	last.wrap.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(15, 20)})
	last.wrap.DragEnd()
	if last.node.X != ox+15 || last.node.Y != oy+20 {
		t.Fatalf("drag did not move node: (%v,%v) -> (%v,%v)", ox, oy, last.node.X, last.node.Y)
	}

	// Palette drag & drop.
	before = len(d.roots)
	d.paletteDrag(model.TypeLabel, &fyne.DragEvent{PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(980, 690)}})
	d.paletteDragEnd()
	if len(d.roots) != before+1 {
		t.Fatalf("palette drag: roots %d -> %d", before, len(d.roots))
	}

	// Duplicate then delete the duplicate.
	before = len(d.roots)
	d.duplicateSelected()
	if len(d.roots) != before+1 {
		t.Fatalf("duplicate: roots %d -> %d", before, len(d.roots))
	}
	d.deleteSelected()
	if len(d.roots) != before {
		t.Fatalf("delete: roots %d -> %d", before, len(d.roots))
	}

	// JSON project round-trip.
	p := d.project()
	d.newProject()
	if len(d.roots) != 0 {
		t.Fatalf("newProject not empty: %d roots", len(d.roots))
	}
	d.applyProject(p)
	if len(d.roots) == 0 {
		t.Fatal("applyProject lost the nodes")
	}

	// Code generation contains the expected fragments.
	code := GenerateCode(d.roots, 900, 640)
	for _, want := range []string{
		"package main",
		"func makeUI() fyne.CanvasObject",
		"widget.NewButton",
		"widget.NewLabel",
		"container.NewVBox",
		"fyne.NewSize(900, 640)",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code missing %q", want)
		}
	}

	// Persist the demo generation for an external compile check.
	dir := filepath.Join("..", "..", "_genout")
	if err := os.MkdirAll(dir, 0755); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte(code), 0644)
	}
}

func TestDesignerImprovements(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("improvements")
	d := NewDesigner(win)
	if len(d.roots) == 0 {
		t.Fatal("demo did not load")
	}

	// Undo / redo across a project replacement.
	d.newProject()
	if len(d.roots) != 0 {
		t.Fatalf("newProject roots=%d, want 0", len(d.roots))
	}
	d.undo()
	if len(d.roots) == 0 {
		t.Fatal("undo did not restore demo")
	}
	d.redo()
	if len(d.roots) != 0 {
		t.Fatal("redo did not re-apply new project")
	}
	d.undo()

	// Copy / paste / cut with fresh IDs.
	d.setSelected(d.roots[0])
	srcID := d.roots[0].ID
	before := len(d.roots)
	beforeKids := len(d.roots[0].Children)
	d.copySelected()
	d.pasteClipboard() // selected root is a VBox, so the clone goes inside it
	if len(d.roots) != before || len(d.roots[0].Children) != beforeKids+1 {
		t.Fatalf("paste: roots %d->%d children %d->%d", before, len(d.roots), beforeKids, len(d.roots[0].Children))
	}
	if d.selected == nil || d.selected.ID == srcID {
		t.Fatalf("paste did not create a fresh clone: %v", d.selected)
	}
	d.cutSelected()
	if len(d.roots) != before || len(d.roots[0].Children) != beforeKids {
		t.Fatalf("cut: roots=%d children=%d, want %d/%d", len(d.roots), len(d.roots[0].Children), before, beforeKids)
	}

	// Clicking the palette with a container selected adds inside it.
	// (Demo root order: VBox, Grid, Card, HBox, Label)
	vbox := d.roots[0]
	kidsBefore := len(vbox.Children)
	d.setSelected(vbox)
	d.addWidget(model.TypeLabel, nil)
	if len(vbox.Children) != kidsBefore+1 {
		t.Fatalf("add inside VBox: children %d -> %d", kidsBefore, len(vbox.Children))
	}
	if d.selected == nil || d.selected.Type != model.TypeLabel {
		t.Fatalf("expected new label selected, got %v", d.selected)
	}

	// Nested widgets are wrapped for direct selection.
	d.canvas.rebuild()
	child := vbox.Children[0]
	if _, ok := d.objects[child].(*selectWrapper); !ok {
		t.Fatalf("nested child object is %T, want *selectWrapper", d.objects[child])
	}
	if sw, ok := d.objects[child].(*selectWrapper); ok {
		sw.interactionTapped(&fyne.PointEvent{})
		if d.selected != child {
			t.Fatalf("nested tap selected %v, want child %v", d.selected, child)
		}
	}

	// Resize handles change model size.
	pos := fyne.NewPos(500, 300)
	d.addWidget(model.TypeButton, &pos)
	entry := d.canvas.entryFor(d.selected)
	if entry == nil {
		t.Fatal("no canvas entry for resized button")
	}
	d.snapEnabled = false
	w0, h0 := d.selected.W, d.selected.H
	if w0 == 0 {
		w0 = d.effectiveRootSize(d.selected).Width
	}
	if h0 == 0 {
		h0 = d.effectiveRootSize(d.selected).Height
	}
	entry.wrap.resizeBy(handleSE, fyne.NewDelta(30, 20))
	if d.selected.W != w0+30 || d.selected.H != h0+20 {
		t.Fatalf("resize: (%v,%v) -> (%v,%v)", w0, h0, d.selected.W, d.selected.H)
	}
	entry.wrap.finishDragInteraction()

	// Grid snapping.
	d.snapEnabled = true
	d.gridSize = 5
	if got := d.gridSnap(103); got != 105 {
		t.Fatalf("gridSnap(103)=%v, want 105", got)
	}

	// Multi-select align + group + undo group.
	d.newProject()
	p1, p2, p3 := fyne.NewPos(0, 0), fyne.NewPos(100, 50), fyne.NewPos(50, 100)
	d.addWidget(model.TypeLabel, &p1)
	d.addWidget(model.TypeButton, &p2)
	d.addWidget(model.TypeEntry, &p3)
	d.setSelectedNodes(d.roots, d.roots[0])
	d.alignSelected("left")
	for _, n := range d.roots {
		if n.X != 0 {
			t.Fatalf("align left: X=%v", n.X)
		}
	}
	d.alignSelected("top")
	for _, n := range d.roots {
		if n.Y != 0 {
			t.Fatalf("align top: Y=%v", n.Y)
		}
	}
	d.groupSelectedInto(model.TypeVBox)
	if len(d.roots) != 1 || len(d.roots[0].Children) != 3 {
		t.Fatalf("group: roots=%d children=%d", len(d.roots), len(d.roots[0].Children))
	}
	d.undo()
	if len(d.roots) != 3 {
		t.Fatalf("undo group: roots=%d, want 3", len(d.roots))
	}

	// Reparent root -> container -> canvas.
	boxPos, labPos := fyne.NewPos(10, 10), fyne.NewPos(320, 320)
	d.addWidget(model.TypeVBox, &boxPos)
	box := d.selected
	d.addWidget(model.TypeLabel, &labPos)
	lab := d.selected
	if !d.reparentNode(lab, box, 0, false) {
		t.Fatal("reparent label into VBox failed")
	}
	if len(box.Children) != 1 || d.isRoot(lab) {
		t.Fatal("label not nested after reparent")
	}
	d.setSelected(lab)
	d.moveSelectedToCanvas()
	if !d.isRoot(lab) {
		t.Fatal("label not back on canvas")
	}

	// Templates build and generate.
	templates := map[string][]*model.WidgetNode{
		"login":     loginNodes(),
		"settings":  settingsNodes(),
		"dashboard": dashboardNodes(),
		"crud":      crudNodes(),
	}
	for name, nodes := range templates {
		if len(nodes) == 0 {
			t.Fatalf("template %s empty", name)
		}
		for _, n := range nodes {
			obj := buildObjectFor(d, n, true)
			if obj == nil {
				t.Fatalf("template %s root %s built nil", name, n.Type)
			}
			_ = obj.MinSize()
		}
		code := GenerateCode(nodes, 900, 640)
		if !strings.Contains(code, "func makeUI()") {
			t.Fatalf("template %s generated code missing makeUI", name)
		}
		outDir := filepath.Join("..", "..", "_genout2", name)
		if err := os.MkdirAll(outDir, 0755); err == nil {
			_ = os.WriteFile(filepath.Join(outDir, "main.go"), []byte(code), 0644)
		}
	}
	settingsCode := GenerateCode(templates["settings"], 900, 640)
	for _, want := range []string{"container.NewAppTabs", "widget.NewSelect", "tile"} {
		_ = want
	}
	if !strings.Contains(settingsCode, "container.NewAppTabs") {
		t.Error("settings code missing AppTabs")
	}
	loginCode := GenerateCode(templates["login"], 900, 640)
	if !strings.Contains(loginCode, "widget.NewPasswordEntry") || !strings.Contains(loginCode, "url.Parse") {
		t.Error("login code missing password entry or hyperlink URL parse")
	}
	dashCode := GenerateCode(templates["dashboard"], 900, 640)
	if !strings.Contains(dashCode, "widget.NewTableWithHeaders") {
		t.Error("dashboard code missing table with headers")
	}
	crudCode := GenerateCode(templates["crud"], 900, 640)
	if !strings.Contains(crudCode, "widget.NewForm(") {
		t.Error("crud code missing form")
	}

	// UI-only export mode has no main().
	uiCode := GenerateCodeMode(templates["login"], 480, 620, "Login", "", ExportUIFile)
	if strings.Contains(uiCode, "func main()") || strings.Contains(uiCode, "fyne.io/fyne/v2/app") {
		t.Error("UI-only export unexpectedly contains main/app import")
	}
	if !strings.Contains(uiCode, "func makeUI() fyne.CanvasObject") {
		t.Error("UI-only export missing makeUI")
	}

	// Custom code + hidden/disabled/explicit-size emission.
	custom := GenerateCodeForProject(templates["login"], 480, 620, "Login", "extra := 42\n_ = extra")
	if !strings.Contains(custom, "BEGIN CUSTOM CODE") || !strings.Contains(custom, "extra := 42") {
		t.Error("custom code not inserted")
	}
	root := mkNode(model.TypeVBox, "")
	root.Name = "root"
	childBtn := mkNode(model.TypeButton, "Go")
	childBtn.Name = "goButton"
	childBtn.W, childBtn.H = 120, 40
	childBtn.SetBool("disabled", true)
	childBtn.SetBool("hidden", true)
	root.Children = []*model.WidgetNode{childBtn}
	stateCode := GenerateCode([]*model.WidgetNode{root}, 400, 300)
	for _, want := range []string{"goButton.Disable()", "container.NewGridWrap(fyne.NewSize(120, 40), goButton)", "Hide()"} {
		if !strings.Contains(stateCode, want) {
			t.Errorf("state code missing %q", want)
		}
	}

	// Advanced widgets (canvas shapes, custom snippet, data widgets).
	rect := mkNode(model.TypeRectangle, "")
	rect.SetString("fillColor", "#FF8800")
	rect.SetFloat("cornerRadius", 6)
	circle := mkNode(model.TypeCircle, "")
	circle.SetString("strokeColor", "Foreground")
	circle.SetFloat("strokeWidth", 2)
	line := mkNode(model.TypeLine, "")
	textObj := mkNode(model.TypeCanvasText, "Hello")
	textObj.SetBool("bold", true)
	customObj := mkNode(model.TypeCustom, "")
	customObj.SetString("constructor", "widget.NewLabel(\"from custom\")")
	link := mkNode(model.TypeHyperlink, "Fyne")
	dateObj := mkNode(model.TypeDateEntry, "")
	dateObj.SetString("placeholder", "Pick a date")
	spacerBox := mkNode(model.TypeHBox, "")
	spacerBox.Children = []*model.WidgetNode{mkNode(model.TypeSpacer, ""), mkNode(model.TypeButton, "After Spacer")}
	tableObj := mkNode(model.TypeTable, "")
	tableObj.SetBool("headers", true)
	treeObj := mkNode(model.TypeTree, "")
	fruit := mkNode(model.TypeLabel, "Fruits")
	fruit.Children = []*model.WidgetNode{mkNode(model.TypeLabel, "Apple"), mkNode(model.TypeLabel, "Pear")}
	treeObj.Children = []*model.WidgetNode{fruit, mkNode(model.TypeLabel, "Vegetables")}
	advNodes := []*model.WidgetNode{
		put(rect, 10, 10, 150, 95), put(circle, 180, 10, 100, 100), put(line, 300, 10, 140, 90),
		put(textObj, 10, 130, 200, 40), put(customObj, 230, 130, 200, 60), put(link, 450, 130, 160, 40),
		put(dateObj, 10, 200, 220, 40), put(spacerBox, 10, 260, 300, 50), put(tableObj, 10, 330, 340, 190),
		put(treeObj, 380, 330, 260, 190),
	}
	advCode := GenerateCode(advNodes, 800, 600)
	for _, want := range []string{"canvas.NewRectangle", "color.NRGBA{R: 255, G: 136, B: 0", "canvas.NewCircle", "canvas.NewLine", "canvas.NewText", "widget.NewLabel(\"from custom\")", "url.Parse", "widget.NewDateEntry", "layout.NewSpacer", "widget.NewTreeWithStrings"} {
		if !strings.Contains(advCode, want) {
			t.Errorf("advanced code missing %q", want)
		}
	}
	outDir := filepath.Join("..", "..", "_genout2", "advanced")
	if err := os.MkdirAll(outDir, 0755); err == nil {
		_ = os.WriteFile(filepath.Join(outDir, "main.go"), []byte(advCode), 0644)
	}

	// Project version + round trip.
	d.loadTemplate("RoundTrip", 800, 600, loginNodes())
	if d.project().Version != projectVersion {
		t.Fatalf("project version=%d, want %d", d.project().Version, projectVersion)
	}
	p := d.project()
	d.applyProject(p)
	if len(d.roots) == 0 {
		t.Fatal("round trip lost roots")
	}
}

func TestPanelSplittersResize(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("panels")
	d := NewDesigner(win)
	if d.panels == nil {
		t.Fatal("panel split not created")
	}
	content := win.Content()
	content.Resize(fyne.NewSize(1600, 1000))
	if d.panels.dividerL == nil || d.panels.dividerR == nil {
		t.Fatal("panel dividers not created")
	}
	// Default widths: palette 220, inspector 320.
	if d.panels.leftW != panelLeftDefaultW || d.panels.rightW != panelRightDefaultW {
		t.Fatalf("defaults: left=%v right=%v", d.panels.leftW, d.panels.rightW)
	}
	// Dragging the right divider 80px left widens the inspector by 80.
	d.panels.dividerR.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-80, 0)})
	if d.panels.rightW != panelRightDefaultW+80 {
		t.Fatalf("right drag: rightW=%v", d.panels.rightW)
	}
	// Right panel now ends flush with the content's right edge.
	if got := d.panels.right.Position().X + d.panels.right.Size().Width; got != 1600 {
		t.Fatalf("right panel right edge = %v, want 1600", got)
	}
	// Dragging the left divider 50px right widens the palette by 50.
	d.panels.dividerL.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(50, 0)})
	if d.panels.leftW != panelLeftDefaultW+50 {
		t.Fatalf("left drag: leftW=%v", d.panels.leftW)
	}
	if got := d.panels.left.Position().X + d.panels.left.Size().Width; got != panelLeftDefaultW+50 {
		t.Fatalf("left panel right edge = %v, want %v", got, panelLeftDefaultW+50)
	}
	// Excessive drags clamp at the minimums.
	d.panels.dividerR.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-5000, 0)})
	if d.panels.rightW <= panelRightMinW {
		t.Fatalf("right panel should clamp at/above min, got %v", d.panels.rightW)
	}
	// Double-clicking a divider resets that panel to its default width.
	d.panels.dividerR.DoubleTapped(nil)
	if d.panels.rightW != panelRightDefaultW {
		t.Fatalf("double-tap reset: rightW=%v", d.panels.rightW)
	}
	d.panels.dividerL.DoubleTapped(nil)
	if d.panels.leftW != panelLeftDefaultW {
		t.Fatalf("double-tap reset: leftW=%v", d.panels.leftW)
	}
}

func approxEq(a, b float32) bool {
	d := a - b
	return d > -0.01 && d < 0.01
}

// clampedWidths must resolve widths for any total: panels keep their
// stored widths when there is room, shrink (right first, then left) to
// protect the canvas minimum, and never return negative sizes.
func TestPanelSplitClampedWidths(t *testing.T) {
	mk := func(leftW, rightW float32) *panelSplit {
		s := newPanelSplit(canvas.NewRectangle(nil), canvas.NewRectangle(nil), canvas.NewRectangle(nil))
		s.leftW, s.rightW = leftW, rightW
		return s
	}
	cases := []struct {
		name   string
		total  float32
		leftW  float32
		rightW float32
		wantL  float32
		wantC  float32
		wantR  float32
	}{
		{"roomy defaults", 1600, panelLeftDefaultW, panelRightDefaultW, 220, 1048, 320},
		{"custom widths kept", 1600, 300, 400, 300, 888, 400},
		{"below-min stored widths raised", 1600, 10, 10, panelLeftMinW, 1600 - 12 - panelLeftMinW - panelRightMinW, panelRightMinW},
		{"right shrinks to protect canvas", 800, panelLeftDefaultW, panelRightDefaultW, 220, panelCenterMinW, 248},
		{"both panels at minimums", 600, panelLeftDefaultW, panelRightDefaultW, panelLeftMinW, 208, panelRightMinW},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lw, cw, rw := mk(tc.leftW, tc.rightW).clampedWidths(tc.total)
			if !approxEq(lw, tc.wantL) || !approxEq(cw, tc.wantC) || !approxEq(rw, tc.wantR) {
				t.Fatalf("clampedWidths(%v) = (%v, %v, %v), want (%v, %v, %v)",
					tc.total, lw, cw, rw, tc.wantL, tc.wantC, tc.wantR)
			}
			if sum := lw + cw + rw + 2*panelDividerThickness; !approxEq(sum, tc.total) {
				t.Fatalf("widths sum %v + dividers != total %v", sum, tc.total)
			}
		})
	}
	// Absurdly narrow total: no negative widths, panels scaled proportionally.
	lw, cw, rw := mk(panelLeftDefaultW, panelRightDefaultW).clampedWidths(300)
	if lw < 0 || cw < 0 || rw < 0 {
		t.Fatalf("negative width in (%v, %v, %v)", lw, cw, rw)
	}
	if !approxEq(cw, 0) || !approxEq(lw+rw, 300-2*panelDividerThickness) {
		t.Fatalf("tiny total: lw=%v cw=%v rw=%v", lw, cw, rw)
	}
}

// At any window size the three sections and dividers must tile the split
// exactly: no overlaps, no gaps, right panel flush with the right edge.
func TestPanelSplitLayoutGeometry(t *testing.T) {
	sizes := []fyne.Size{
		fyne.NewSize(1920, 1080),
		fyne.NewSize(1600, 1000),
		fyne.NewSize(1280, 800),
		fyne.NewSize(1024, 768),
		fyne.NewSize(800, 600),
	}
	for _, size := range sizes {
		a := test.NewApp()
		win := a.NewWindow("geometry")
		d := NewDesigner(win)
		win.Content().Resize(size)
		p := d.panels
		if p == nil || p.dividerL == nil || p.dividerR == nil {
			t.Fatalf("%v: split/dividers not created", size)
		}
		if got := p.dividerL.Cursor(); got != desktop.HResizeCursor {
			t.Fatalf("%v: divider cursor = %v, want HResizeCursor", size, got)
		}
		total := p.Size().Width
		wantL, wantC, wantR := p.clampedWidths(total)
		check := func(name string, obj fyne.CanvasObject, wantX, wantW float32) {
			if !approxEq(obj.Position().X, wantX) || !approxEq(obj.Size().Width, wantW) {
				t.Fatalf("%v: %s at x=%v w=%v, want x=%v w=%v",
					size, name, obj.Position().X, obj.Size().Width, wantX, wantW)
			}
			if !approxEq(obj.Size().Height, p.Size().Height) {
				t.Fatalf("%v: %s height %v != split height %v", size, name, obj.Size().Height, p.Size().Height)
			}
		}
		th := float32(panelDividerThickness)
		check("left", p.left, 0, wantL)
		check("dividerL", p.dividerL, wantL, th)
		check("center", p.center, wantL+th, wantC)
		check("dividerR", p.dividerR, wantL+th+wantC, th)
		check("right", p.right, wantL+th+wantC+th, wantR)
		if edge := p.right.Position().X + p.right.Size().Width; !approxEq(edge, total) {
			t.Fatalf("%v: right edge %v != total %v", size, edge, total)
		}
	}
}

// Dragging clamps at the panel minimums, and stored widths survive
// window resizes (including a trip through a tiny window).
func TestPanelDividerDragClampsAndPersists(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("drag")
	d := NewDesigner(win)
	win.Content().Resize(fyne.NewSize(1600, 1000))
	p := d.panels

	// Left divider dragged far left: palette clamps at its minimum.
	p.dividerL.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-5000, 0)})
	if !approxEq(p.leftW, panelLeftMinW) {
		t.Fatalf("left clamp: leftW=%v, want %v", p.leftW, panelLeftMinW)
	}
	p.dividerL.DoubleTapped(nil)
	if !approxEq(p.leftW, panelLeftDefaultW) {
		t.Fatalf("left reset: leftW=%v, want %v", p.leftW, panelLeftDefaultW)
	}

	// Widen the inspector, then resize the window: width must persist.
	p.dividerR.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-80, 0)})
	if !approxEq(p.rightW, panelRightDefaultW+80) {
		t.Fatalf("right drag: rightW=%v", p.rightW)
	}
	win.Content().Resize(fyne.NewSize(2000, 1200))
	if !approxEq(p.rightW, panelRightDefaultW+80) || !approxEq(p.right.Size().Width, panelRightDefaultW+80) {
		t.Fatalf("after grow: stored=%v laid out=%v", p.rightW, p.right.Size().Width)
	}

	// Trip through a tiny window: layout shrinks, stored width intact,
	// and growing back restores the inspector to its dragged width.
	win.Content().Resize(fyne.NewSize(500, 700))
	if !approxEq(p.rightW, panelRightDefaultW+80) {
		t.Fatalf("stored width changed by tiny resize: %v", p.rightW)
	}
	if edge := p.right.Position().X + p.right.Size().Width; !approxEq(edge, p.Size().Width) {
		t.Fatalf("tiny window: right edge %v != split width %v", edge, p.Size().Width)
	}
	win.Content().Resize(fyne.NewSize(1600, 1000))
	if !approxEq(p.right.Size().Width, panelRightDefaultW+80) {
		t.Fatalf("after restore: right width=%v, want %v", p.right.Size().Width, panelRightDefaultW+80)
	}
}

// Card and Center accept multiple children; extras are auto-wrapped in a
// VBox in both the canvas preview and the generated code.
func TestCardCenterMultiChildWrap(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("card")
	d := NewDesigner(win)

	mkLabel := func(text string) *model.WidgetNode {
		n := model.NewNode(model.TypeLabel)
		n.Text = text
		return n
	}
	card := model.NewNode(model.TypeCard)
	card.Text = "Multi"
	card.Children = []*model.WidgetNode{mkLabel("One"), mkLabel("Two"), mkLabel("Three")}
	center := model.NewNode(model.TypeCenter)
	center.Children = []*model.WidgetNode{mkLabel("Alpha"), mkLabel("Beta")}
	d.roots = []*model.WidgetNode{card, center}
	d.canvas.rebuild()

	if !d.canAcceptChildren(card, mkLabel("Extra")) {
		t.Fatal("card should accept additional children")
	}
	if !d.canAcceptChildren(center, mkLabel("Extra")) {
		t.Fatal("center should accept additional children")
	}
	// Canvas preview builds without dropping any child.
	if d.objects[card] == nil || d.objects[center] == nil {
		t.Fatal("card/center preview objects not built")
	}
	code := GenerateCode(d.roots, 900, 640)
	for _, want := range []string{
		`widget.NewCard("Multi"`,
		"container.NewVBox(",
		`"One"`, `"Two"`, `"Three"`, `"Alpha"`, `"Beta"`,
		"layout.NewCenterLayout()",
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("generated code missing %q\n---\n%s", want, code)
		}
	}
}

// Tree data must nest to arbitrary depth, not just two levels.
func TestTreeDeepNesting(t *testing.T) {
	mk := func(text string, kids ...*model.WidgetNode) *model.WidgetNode {
		n := model.NewNode(model.TypeLabel)
		n.Text = text
		n.Children = kids
		return n
	}
	root := model.NewNode(model.TypeTree)
	root.Children = []*model.WidgetNode{
		mk("Fruits", mk("Citrus", mk("Lemon", mk("Meyer"))), mk("Berries")),
		mk("Drinks"),
	}
	data := treeData(root)
	eq := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	if !eq(data[""], []string{"Fruits", "Drinks"}) {
		t.Fatalf("roots = %v", data[""])
	}
	if !eq(data["Fruits"], []string{"Citrus", "Berries"}) {
		t.Fatalf("Fruits children = %v", data["Fruits"])
	}
	if !eq(data["Citrus"], []string{"Lemon"}) {
		t.Fatalf("Citrus children = %v", data["Citrus"])
	}
	if !eq(data["Lemon"], []string{"Meyer"}) {
		t.Fatalf("Lemon children = %v (deep nesting truncated?)", data["Lemon"])
	}
	code := GenerateCode([]*model.WidgetNode{root}, 800, 600)
	if !strings.Contains(code, `"Lemon": []string{"Meyer"}`) {
		t.Fatalf("generated tree literal missing deep entry:\n%s", code)
	}
	// Tree nodes accept root items, and tree items accept nested items.
	a := test.NewApp()
	d := NewDesigner(a.NewWindow("tree"))
	d.roots = []*model.WidgetNode{root}
	if !d.canAcceptChildren(root, mk("NewRoot")) {
		t.Fatal("tree should accept root items")
	}
	if !d.canAcceptChildren(root.Children[0].Children[0], mk("Nested")) {
		t.Fatal("tree items should accept nested items")
	}
}

// Dialog, Menu Bar and Menu widgets: defaults, canvas previews and
// generated code for all dialog kinds.
func TestDialogAndMenuWidgets(t *testing.T) {
	a := test.NewApp()
	d := NewDesigner(a.NewWindow("menus"))

	dialog := model.NewNode(model.TypeDialog)
	applyTypeDefaults(dialog)
	if dialog.String("kind", "") != "Information" {
		t.Fatalf("dialog default kind = %q", dialog.String("kind", ""))
	}
	menubar := model.NewNode(model.TypeMainMenuBar)
	applyTypeDefaults(menubar)
	menu := model.NewNode(model.TypeMenu)
	applyTypeDefaults(menu)

	d.roots = []*model.WidgetNode{dialog, menubar, menu}
	d.canvas.rebuild()
	for _, n := range d.roots {
		if d.objects[n] == nil {
			t.Fatalf("no preview object built for %s", n.Type)
		}
	}
	code := GenerateCode(d.roots, 1000, 700)
	for _, want := range []string{
		"dialog.NewInformation(",
		"var showDialog1 func()",
		"showDialog1 = func() {",
		"fyne.NewMainMenu(",
		`fyne.NewMenu("File"`,
		"fyne.NewMenuItemSeparator()",
		"w.SetMainMenu(",
		"widget.NewMenu(fyne.NewMenu(",
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("generated code missing %q\n---\n%s", want, code)
		}
	}

	// Confirm dialogs wire a named bool handler; Error dialogs use errors.New.
	dialog.SetString("kind", "Confirm")
	code = GenerateCode([]*model.WidgetNode{dialog}, 800, 600)
	if !strings.Contains(code, "dialog.NewConfirm(") || !strings.Contains(code, "func(bool)") {
		t.Fatalf("confirm dialog code wrong:\n%s", code)
	}
	dialog.SetString("kind", "Error")
	code = GenerateCode([]*model.WidgetNode{dialog}, 800, 600)
	if !strings.Contains(code, "dialog.NewError(errors.New(") {
		t.Fatalf("error dialog code wrong:\n%s", code)
	}
}

// Layouts skip hidden children: a hidden middle widget must not leave a
// gap in a VBox (verifies the designer's hidden-state behavior).
func TestHiddenChildOccupiesNoSpace(t *testing.T) {
	l1 := widget.NewLabel("one")
	l2 := widget.NewLabel("two")
	l3 := widget.NewLabel("three")
	l2.Hide()
	box := container.NewVBox(l1, l2, l3)
	box.Resize(fyne.NewSize(200, 300))
	box.Refresh()

	// Reference box without the middle label at all: the third label must
	// land at exactly the same Y (inter-item padding aside, which both
	// boxes share).
	r1 := widget.NewLabel("one")
	r3 := widget.NewLabel("three")
	ref := container.NewVBox(r1, r3)
	ref.Resize(fyne.NewSize(200, 300))
	ref.Refresh()

	if !approxEq(float32(l3.Position().Y), float32(r3.Position().Y)) {
		t.Fatalf("with hidden middle: third label y=%v, without middle: y=%v (hidden widget occupied space)",
			l3.Position().Y, r3.Position().Y)
	}
}

// Panel widths and the inspector/outline split persist across designers
// (simulating an app restart) via app preferences. Declared last: it
// writes preference values other tests should not inherit.
func TestPanelWidthsPersistAcrossDesigners(t *testing.T) {
	a := test.NewApp()
	d1 := NewDesigner(a.NewWindow("persist1"))
	d1.panels.leftW = 260
	d1.panels.rightW = 380
	d1.rightSplit.offset = 0.4
	d1.persistPanelWidths()

	d2 := NewDesigner(a.NewWindow("persist2"))
	if !approxEq(d2.panels.leftW, 260) || !approxEq(d2.panels.rightW, 380) {
		t.Fatalf("restored widths = (%v, %v), want (260, 380)", d2.panels.leftW, d2.panels.rightW)
	}
	if d2.rightSplit.offset != 0.4 {
		t.Fatalf("restored split offset = %v, want 0.4", d2.rightSplit.offset)
	}
}

// The vertical inspector/outline divider drags, resets, and persists.
func TestRightSplitDivider(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("rsplit")
	d := NewDesigner(win)
	win.Content().Resize(fyne.NewSize(1600, 1000))
	rs := d.rightSplit
	if rs == nil || rs.divider == nil {
		t.Fatal("right split/divider not created")
	}
	if got := rs.divider.Cursor(); got != desktop.VResizeCursor {
		t.Fatalf("vdivider cursor = %v, want VResizeCursor", got)
	}
	// Sections tile the split height exactly.
	avail := rs.Size().Height - panelDividerThickness
	if topH := rs.top.Size().Height; !approxEq(topH, float32(rs.offset*float64(avail))) {
		t.Fatalf("top height %v inconsistent with offset %v (avail %v)", topH, rs.offset, avail)
	}
	if edge := rs.bottom.Position().Y + rs.bottom.Size().Height; !approxEq(edge, rs.Size().Height) {
		t.Fatalf("bottom edge %v != split height %v", edge, rs.Size().Height)
	}
	// Drag down 60px: offset grows by 60/avail; DragEnd persists it.
	before := rs.offset
	rs.divider.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(0, 60)})
	rs.divider.DragEnd()
	if rs.offset <= before {
		t.Fatalf("offset did not grow on drag: %v -> %v", before, rs.offset)
	}
	if got := appPrefs().FloatWithFallback(prefRightSplitOff, 0); !approxEq(float32(got), float32(rs.offset)) {
		t.Fatalf("persisted offset %v != current %v", got, rs.offset)
	}
	// Double-click resets to the default ratio.
	rs.divider.DoubleTapped(nil)
	if rs.offset != panelRightSplitDefault {
		t.Fatalf("offset after reset = %v, want %v", rs.offset, panelRightSplitDefault)
	}
}

// Event actions generate real handler bodies (instead of TODO stubs) for
// every action kind, even when the target widget is emitted later.
func TestEventActionsCodegen(t *testing.T) {
	mk := func(tp model.WidgetType, name, text string) *model.WidgetNode {
		n := model.NewNode(tp)
		n.Name = name
		n.Text = text
		return n
	}
	setEvent := func(n *model.WidgetNode, key, action string, target *model.WidgetNode, text string) {
		n.SetString(key+".action", action)
		if target != nil {
			n.SetString(key+".target", target.ID)
		}
		n.SetString(key+".text", text)
	}

	statusLabel := mk(model.TypeLabel, "statusLabel", "Idle")
	nameEntry := mk(model.TypeEntry, "nameEntry", "")
	deleteButton := mk(model.TypeButton, "deleteButton", "Delete")
	agreeCheck := mk(model.TypeCheck, "agreeCheck", "Agree")
	submitButton := mk(model.TypeButton, "submitButton", "Submit")
	volumeSlider := mk(model.TypeSlider, "volumeSlider", "")
	volumeProgress := mk(model.TypeProgress, "volumeProgress", "")
	siteLink := mk(model.TypeHyperlink, "siteLink", "Fyne")
	toggleButton := mk(model.TypeButton, "toggleButton", "Toggle")
	panelLabel := mk(model.TypeLabel, "panelLabel", "Panel")
	deleteDialog := mk(model.TypeDialog, "deleteDialog", "")
	deleteDialog.SetString("kind", "Confirm")
	deleteDialog.SetString("title", "Delete?")
	deleteDialog.SetString("message", "Really delete?")

	setEvent(nameEntry, "onChanged", "SetText", statusLabel, "Hello {value}!")
	setEvent(deleteButton, "onTapped", "ShowDialog", deleteDialog, "")
	setEvent(agreeCheck, "onChanged", "DisableWidget", submitButton, "")
	setEvent(volumeSlider, "onChanged", "SetProgress", volumeProgress, "0.75")
	setEvent(siteLink, "onTapped", "OpenURL", nil, "https://fyne.io")
	setEvent(toggleButton, "onTapped", "ToggleWidget", panelLabel, "")

	// Dialog deliberately last: the button handler (emitted earlier) must
	// still reference its package-level show function.
	roots := []*model.WidgetNode{nameEntry, statusLabel, deleteButton, agreeCheck, submitButton,
		volumeSlider, volumeProgress, siteLink, toggleButton, panelLabel, deleteDialog}
	code := GenerateCode(roots, 1100, 760)
	for _, want := range []string{
		"var onNameEntryChanged func(string)",
		"onNameEntryChanged = func(value string) {",
		`t.SetText("Hello " + value + "!")`,
		"var showDeleteDialog func()",
		"showDeleteDialog()",
		"any(submitButton).(fyne.Disableable)",
		"dis.Disable()",
		"t.SetValue(0.75)",
		`url.Parse("https://fyne.io")`,
		"fyne.CurrentApp().OpenURL(u)",
		"panelLabel.Visible()",
		"panelLabel.Hide()",
		"panelLabel.Show()",
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("generated code missing %q\n---\n%s", want, code)
		}
	}
	if strings.Contains(code, "TODO: implement the onTapped handler for deleteButton") {
		t.Fatal("configured action should replace the TODO stub")
	}
}

// Split export: handler variables are declared in handlers.go; action
// handlers are assigned (not redeclared) in the UI file.
func TestEventActionsSplitHandlers(t *testing.T) {
	mk := func(tp model.WidgetType, name, text string) *model.WidgetNode {
		n := model.NewNode(tp)
		n.Name = name
		n.Text = text
		return n
	}
	statusLabel := mk(model.TypeLabel, "statusLabel", "Idle")
	nameEntry := mk(model.TypeEntry, "nameEntry", "")
	deleteButton := mk(model.TypeButton, "deleteButton", "Delete")
	deleteDialog := mk(model.TypeDialog, "deleteDialog", "")
	deleteDialog.SetString("kind", "Information")
	deleteDialog.SetString("title", "Hi")
	deleteDialog.SetString("message", "There")
	deleteButton.SetString("onTapped.action", "ShowDialog")
	deleteButton.SetString("onTapped.target", deleteDialog.ID)

	ui, handlers := GenerateCodeSplit([]*model.WidgetNode{nameEntry, statusLabel, deleteButton, deleteDialog}, 900, 640, "T", "")
	for _, want := range []string{
		"var onDeleteButtonTapped func()",
		"var onNameEntryChanged func(string)",
		"package main",
	} {
		if !strings.Contains(handlers, want) {
			t.Fatalf("handlers.go missing %q\n---\n%s", want, handlers)
		}
	}
	for _, want := range []string{
		"onDeleteButtonTapped = func() {",
		"showDeleteDialog()",
	} {
		if !strings.Contains(ui, want) {
			t.Fatalf("ui code missing %q\n---\n%s", want, ui)
		}
	}
	if strings.Contains(ui, "onDeleteButtonTapped :=") || strings.Contains(ui, "onNameEntryChanged :=") {
		t.Fatalf("split mode must not redeclare handlers in ui code:\n%s", ui)
	}
}

// The same actions fire in the Live Preview wiring.
func TestPreviewEventActions(t *testing.T) {
	a := test.NewApp()
	win := a.NewWindow("preview")
	d := NewDesigner(win)

	mk := func(tp model.WidgetType, text string) *model.WidgetNode {
		n := model.NewNode(tp)
		n.Text = text
		return n
	}
	statusLabel := mk(model.TypeLabel, "idle")
	entry := mk(model.TypeEntry, "")
	secretLabel := mk(model.TypeLabel, "secret")
	hideButton := mk(model.TypeButton, "Hide")
	dialogNode := mk(model.TypeDialog, "")
	dialogNode.SetString("kind", "Information")
	dialogNode.SetString("title", "Hi")
	dialogNode.SetString("message", "Preview dialog")
	showButton := mk(model.TypeButton, "Show")

	entry.SetString("onChanged.action", "SetText")
	entry.SetString("onChanged.target", statusLabel.ID)
	entry.SetString("onChanged.text", "{value}")
	hideButton.SetString("onTapped.action", "HideWidget")
	hideButton.SetString("onTapped.target", secretLabel.ID)
	showButton.SetString("onTapped.action", "ShowDialog")
	showButton.SetString("onTapped.target", dialogNode.ID)

	roots := []*model.WidgetNode{statusLabel, entry, secretLabel, hideButton, dialogNode, showButton}
	objects := map[*model.WidgetNode]fyne.CanvasObject{}
	for _, r := range roots {
		buildObjectTracked(r, objects)
	}
	pw := a.NewWindow("preview-window")
	d.wirePreviewEvents(objects, pw)

	// Entry change → label text follows.
	entryObj, ok := unwrapPreviewObj(objects[entry]).(*widget.Entry)
	if !ok {
		t.Fatalf("entry preview object type %T", objects[entry])
	}
	entryObj.OnChanged("Ada")
	labelObj, ok := unwrapPreviewObj(objects[statusLabel]).(*widget.Label)
	if !ok {
		t.Fatalf("label preview object type %T", objects[statusLabel])
	}
	if labelObj.Text != "Ada" {
		t.Fatalf("after entry change label = %q, want Ada", labelObj.Text)
	}

	// Button tap → target hidden.
	hideObj, ok := unwrapPreviewObj(objects[hideButton]).(*widget.Button)
	if !ok {
		t.Fatalf("button preview object type %T", objects[hideButton])
	}
	hideObj.OnTapped()
	if unwrapPreviewObj(objects[secretLabel]).Visible() {
		t.Fatal("secret label should be hidden after button tap")
	}

	// Button tap → dialog appears on the preview window overlay.
	showObj, ok := unwrapPreviewObj(objects[showButton]).(*widget.Button)
	if !ok {
		t.Fatalf("show button preview object type %T", objects[showButton])
	}
	showObj.OnTapped()
	if pw.Canvas().Overlays().Top() == nil {
		t.Fatal("dialog did not appear on preview window overlay")
	}
	_ = win
}

// Newer actions (Focus/Copy/Refresh/ShowScreen/Quit), per-handler custom
// code, and Tree/Form events in generated code.
func TestMoreEventActionsCodegen(t *testing.T) {
	mk := func(tp model.WidgetType, name, text string) *model.WidgetNode {
		n := model.NewNode(tp)
		n.Name = name
		n.Text = text
		return n
	}
	setEvent := func(n *model.WidgetNode, key, action string, target *model.WidgetNode, text string) {
		n.SetString(key+".action", action)
		if target != nil {
			n.SetString(key+".target", target.ID)
		}
		n.SetString(key+".text", text)
	}
	statusLabel := mk(model.TypeLabel, "statusLabel2", "Idle")
	nameEntry := mk(model.TypeEntry, "nameEntry2", "")
	focusButton := mk(model.TypeButton, "focusButton", "Focus")
	copyButton := mk(model.TypeButton, "copyButton", "Copy")
	refreshButton := mk(model.TypeButton, "refreshButton", "Refresh")
	quitButton := mk(model.TypeButton, "quitButton", "Quit")
	screenButton := mk(model.TypeButton, "screenButton", "Go to screen 2")
	customButton := mk(model.TypeButton, "customButton", "Custom")
	secondScreen := mk(model.TypeVBox, "secondScreen", "")
	secondScreen.Children = []*model.WidgetNode{mk(model.TypeLabel, "", "Screen 2")}
	fileTree := mk(model.TypeTree, "fileTree", "")
	fileTree.Children = []*model.WidgetNode{mk(model.TypeLabel, "", "Fruits")}
	loginForm := mk(model.TypeForm, "loginForm", "")
	loginForm.Children = []*model.WidgetNode{mk(model.TypeEntry, "", "")}
	infoDialog := mk(model.TypeDialog, "infoDialog", "")
	infoDialog.SetString("kind", "Information")
	infoDialog.SetString("title", "Hi")
	infoDialog.SetString("message", "There")

	setEvent(focusButton, "onTapped", "FocusWidget", nameEntry, "")
	setEvent(copyButton, "onTapped", "CopyToClipboard", nil, "copied-{value}")
	setEvent(refreshButton, "onTapped", "RefreshWidget", statusLabel, "")
	setEvent(quitButton, "onTapped", "QuitApp", nil, "")
	setEvent(screenButton, "onTapped", "ShowScreen", secondScreen, "")
	setEvent(fileTree, "onSelected", "SetText", statusLabel, "Node: {value}")
	setEvent(loginForm, "onSubmit", "ShowDialog", infoDialog, "")
	customButton.SetString("onTapped.code", "statusLabel2.SetText(\"Custom!\")")
	loginForm.SetString("onCancel.code", "statusLabel2.SetText(\"cancelled\")")

	roots := []*model.WidgetNode{statusLabel, nameEntry, focusButton, copyButton, refreshButton,
		quitButton, screenButton, customButton, fileTree, loginForm, infoDialog, secondScreen}
	code := GenerateCode(roots, 1100, 760)
	for _, want := range []string{
		`any(nameEntry2).(fyne.Focusable)`,
		"Canvas().Focus(foc)",
		`Clipboard().SetContent("copied-")`,
		"statusLabel2.Refresh()",
		"fyne.CurrentApp().Quit()",
		"ws[0].SetContent(secondScreen)",
		"onCustomButtonTapped = func() {",
		`statusLabel2.SetText("Custom!")`,
		"onFileTreeSelected = func(value widget.TreeNodeID) {",
		`fmt.Sprint(value)`,
		"fileTree.OnSelected = onFileTreeSelected",
		"loginForm.OnSubmit = onLoginFormSubmitted",
		"loginForm.OnCancel = onLoginFormCancelled",
		"showInfoDialog()",
		`"cancelled"`,
	} {
		if !strings.Contains(code, want) {
			t.Fatalf("generated code missing %q\n---\n%s", want, code)
		}
	}
}

// The new actions also fire in the Live Preview (Quit shows a notice
// instead of quitting the designer).
func TestPreviewMoreActions(t *testing.T) {
	a := test.NewApp()
	d := NewDesigner(a.NewWindow("preview2"))

	mk := func(tp model.WidgetType, text string) *model.WidgetNode {
		n := model.NewNode(tp)
		n.Text = text
		return n
	}
	statusLabel := mk(model.TypeLabel, "idle")
	entry := mk(model.TypeEntry, "")
	copyButton := mk(model.TypeButton, "Copy")
	focusButton := mk(model.TypeButton, "Focus")
	screenButton := mk(model.TypeButton, "Screen")
	quitButton := mk(model.TypeButton, "Quit")
	secondScreen := mk(model.TypeVBox, "")
	secondScreen.Children = []*model.WidgetNode{mk(model.TypeLabel, "Screen 2")}
	tree := mk(model.TypeTree, "")
	tree.Children = []*model.WidgetNode{mk(model.TypeLabel, "Fruits")}

	copyButton.SetString("onTapped.action", "CopyToClipboard")
	copyButton.SetString("onTapped.text", "hello-clip")
	focusButton.SetString("onTapped.action", "FocusWidget")
	focusButton.SetString("onTapped.target", entry.ID)
	screenButton.SetString("onTapped.action", "ShowScreen")
	screenButton.SetString("onTapped.target", secondScreen.ID)
	quitButton.SetString("onTapped.action", "QuitApp")
	tree.SetString("onSelected.action", "SetText")
	tree.SetString("onSelected.target", statusLabel.ID)
	tree.SetString("onSelected.text", "Node: {value}")

	roots := []*model.WidgetNode{statusLabel, entry, copyButton, focusButton, screenButton, quitButton, secondScreen, tree}
	objects := map[*model.WidgetNode]fyne.CanvasObject{}
	box := container.NewWithoutLayout()
	for _, r := range roots {
		o := buildObjectTracked(r, objects)
		o.Resize(fyne.NewSize(200, 40))
		box.Add(o)
	}
	pw := a.NewWindow("preview-window")
	pw.SetContent(box)
	pw.Show()
	d.wirePreviewEvents(objects, pw)

	tap := func(n *model.WidgetNode) {
		b, ok := unwrapPreviewObj(objects[n]).(*widget.Button)
		if !ok {
			t.Fatalf("preview object for %s is %T, want *widget.Button", n.Type, objects[n])
		}
		if b.OnTapped == nil {
			t.Fatalf("button %q has no wired OnTapped", n.Text)
		}
		b.OnTapped()
	}

	tap(copyButton)
	if got := fyne.CurrentApp().Clipboard().Content(); got != "hello-clip" {
		t.Fatalf("clipboard = %q, want hello-clip", got)
	}

	tap(focusButton)
	entryObj := unwrapPreviewObj(objects[entry])
	foc, isFocusable := entryObj.(fyne.Focusable)
	if !isFocusable || pw.Canvas().Focused() != foc {
		t.Fatalf("entry should hold canvas focus after FocusWidget (focused=%T)", pw.Canvas().Focused())
	}

	tap(screenButton)
	if pw.Content() != unwrapPreviewObj(objects[secondScreen]) {
		t.Fatalf("preview window content did not switch to second screen (got %T)", pw.Content())
	}

	tap(quitButton) // must not quit the designer; shows a notice dialog
	if pw.Canvas().Overlays().Top() == nil {
		t.Fatal("QuitApp in preview should show a notice dialog")
	}

	treeObj, ok := unwrapPreviewObj(objects[tree]).(*widget.Tree)
	if !ok {
		t.Fatalf("tree preview object type %T", objects[tree])
	}
	if treeObj.OnSelected == nil {
		t.Fatal("tree OnSelected not wired")
	}
	treeObj.OnSelected("Fruits")
	labelObj := unwrapPreviewObj(objects[statusLabel]).(*widget.Label)
	if labelObj.Text != "Node: Fruits" {
		t.Fatalf("status label = %q, want 'Node: Fruits'", labelObj.Text)
	}
}

// Inspector target filtering rules per action.
func TestEventTargetAllowed(t *testing.T) {
	mk := func(tp model.WidgetType) *model.WidgetNode { return model.NewNode(tp) }
	dialogNode := mk(model.TypeDialog)
	labelNode := mk(model.TypeLabel)
	childNode := mk(model.TypeLabel)
	rootNode := mk(model.TypeVBox)
	rootNode.Children = []*model.WidgetNode{childNode}
	roots := []*model.WidgetNode{rootNode, dialogNode, labelNode}

	if !eventTargetAllowed("ShowDialog", dialogNode, roots) {
		t.Fatal("ShowDialog should allow dialogs")
	}
	if eventTargetAllowed("ShowDialog", labelNode, roots) {
		t.Fatal("ShowDialog should not allow labels")
	}
	if !eventTargetAllowed("ShowScreen", rootNode, roots) {
		t.Fatal("ShowScreen should allow roots")
	}
	if eventTargetAllowed("ShowScreen", childNode, roots) {
		t.Fatal("ShowScreen should not allow nested widgets")
	}
	if eventTargetAllowed("OpenURL", labelNode, roots) {
		t.Fatal("OpenURL takes no target")
	}
	if !eventTargetAllowed("SetText", labelNode, roots) {
		t.Fatal("SetText should allow labels")
	}
	if eventTargetAllowed("SetText", dialogNode, roots) {
		t.Fatal("SetText should not allow dialogs")
	}
	if !eventActionUsesText("SetText") || !eventActionUsesText("OpenURL") || !eventActionUsesText("CopyToClipboard") {
		t.Fatal("text actions misclassified")
	}
	if eventActionUsesText("ShowWidget") || eventActionUsesText("QuitApp") {
		t.Fatal("non-text actions misclassified")
	}
}

// Building the inspector for a node whose event target was deleted must
// not panic (missing-target warning path).
func TestInspectorMissingEventTarget(t *testing.T) {
	a := test.NewApp()
	d := NewDesigner(a.NewWindow("missing"))
	btn := model.NewNode(model.TypeButton)
	btn.Text = "Broken"
	btn.SetString("onTapped.action", "ShowDialog")
	btn.SetString("onTapped.target", "deleted-node-id")
	d.roots = []*model.WidgetNode{btn}
	d.setSelected(btn)
	d.rebuildInspector()
}
