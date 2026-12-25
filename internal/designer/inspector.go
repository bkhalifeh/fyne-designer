package designer

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// rebuildInspector refreshes the properties panel for the current selection
// (or shows window settings when nothing is selected).
func (d *Designer) rebuildInspector() {
	var content fyne.CanvasObject
	switch {
	case len(d.selectedNodes) > 1:
		content = d.multiSelectionForm()
	case d.selected == nil:
		content = d.windowSettingsForm()
	default:
		content = d.nodeForm(d.selected)
	}
	d.inspectorBox.Objects = []fyne.CanvasObject{content}
	d.inspectorBox.Refresh()
	if d.inspectorScroll != nil {
		d.inspectorScroll.ScrollToTop()
	}
}

func labeledRow(label string, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, widget.NewLabel(label), nil, obj)
}

func boldLabel(s string) *widget.Label {
	return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

func hintLabel(s string) *widget.Label {
	l := widget.NewLabel(s)
	l.Wrapping = fyne.TextWrapWord
	return l
}

func (d *Designer) matchesFilter(pd model.PropertyDef) bool {
	if d.inspectorFilter == "" {
		return true
	}
	return strings.Contains(strings.ToLower(pd.Label), d.inspectorFilter) ||
		strings.Contains(strings.ToLower(pd.Key), d.inspectorFilter)
}

// windowSettingsForm is shown when no widget is selected.
func (d *Designer) windowSettingsForm() fyne.CanvasObject {
	titleEntry := widget.NewEntry()
	titleEntry.SetText(d.winTitle)
	titleEntry.OnChanged = func(s string) {
		d.pushHistory("window:title")
		d.winTitle = s
		if s != "" {
			d.win.SetTitle("Fyne Designer — " + s)
		}
		d.updateStatus()
	}

	wEntry := widget.NewEntry()
	wEntry.SetText(fmt.Sprintf("%g", d.winW))
	wEntry.OnChanged = func(s string) {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && f > 0 {
			d.pushHistory("window:width")
			d.winW = f
			d.updateStatus()
		}
	}

	hEntry := widget.NewEntry()
	hEntry.SetText(fmt.Sprintf("%g", d.winH))
	hEntry.OnChanged = func(s string) {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && f > 0 {
			d.pushHistory("window:height")
			d.winH = f
			d.updateStatus()
		}
	}

	codeEntry := widget.NewMultiLineEntry()
	codeEntry.SetPlaceHolder("// Custom Go code inserted in makeUI() before the return.")
	codeEntry.SetText(d.customCode)
	codeEntry.OnChanged = func(s string) {
		d.pushHistory("window:customCode")
		d.customCode = s
		d.updateStatus()
	}

	canvasBtn := widget.NewButtonWithIcon("Canvas Settings…", nil, func() { d.showCanvasSettings() })

	return container.NewVBox(
		boldLabel("Window"),
		labeledRow("Title", titleEntry),
		labeledRow("Width", wEntry),
		labeledRow("Height", hEntry),
		widget.NewSeparator(),
		boldLabel("Generated code"),
		hintLabel("Inserted verbatim inside makeUI() before the final return. Use it for extra setup around your widgets."),
		codeEntry,
		widget.NewSeparator(),
		boldLabel("Canvas"),
		hintLabel(fmt.Sprintf("Device: %s (%gx%g) • Zoom: %d%% • Snap: %v", d.deviceName, d.surfaceW, d.surfaceH, int(d.viewZoom()*100+0.5), d.snapEnabled)),
		canvasBtn,
		widget.NewSeparator(),
		hintLabel("• Click any widget (including nested ones) to select it; double-click a container to select its first child.\n• Drag widgets to move them, drag another palette item or a nested widget onto a container to reparent it.\n• Drag on empty canvas for multi-selection rubber band.\n• Arrow keys nudge, Shift+arrows nudge by 10, Ctrl+Z/Y undo/redo, Delete removes."),
	)
}

// multiSelectionForm replaces the inspector when several widgets are selected.
func (d *Designer) multiSelectionForm() fyne.CanvasObject {
	nodes := d.selectionNodes()
	var names []string
	for i, n := range nodes {
		if i >= 5 {
			names = append(names, "…")
			break
		}
		names = append(names, string(n.Type))
	}
	btn := func(label string, fn func()) *widget.Button {
		return widget.NewButton(label, fn)
	}
	return container.NewVBox(
		boldLabel(fmt.Sprintf("%d widgets selected", len(nodes))),
		hintLabel("Primary: "+displayName(d.selected)+"\n"+strings.Join(names, ", ")),
		widget.NewSeparator(),
		boldLabel("Align"),
		container.NewHBox(
			btn("Left", func() { d.alignSelected("left") }),
			btn("Center", func() { d.alignSelected("center") }),
			btn("Right", func() { d.alignSelected("right") }),
		),
		container.NewHBox(
			btn("Top", func() { d.alignSelected("top") }),
			btn("Middle", func() { d.alignSelected("middle") }),
			btn("Bottom", func() { d.alignSelected("bottom") }),
		),
		widget.NewSeparator(),
		boldLabel("Arrange"),
		container.NewHBox(
			btn("Distribute H", func() { d.distributeSelected(true) }),
			btn("Distribute V", func() { d.distributeSelected(false) }),
			btn("Match Size", func() { d.matchSelectedSize() }),
		),
		widget.NewSeparator(),
		boldLabel("Group into layout"),
		container.NewHBox(
			btn("VBox", func() { d.groupSelectedInto(model.TypeVBox) }),
			btn("HBox", func() { d.groupSelectedInto(model.TypeHBox) }),
			btn("Grid", func() { d.groupSelectedInto(model.TypeGrid) }),
		),
		widget.NewSeparator(),
		container.NewHBox(
			widget.NewButtonWithIcon("Copy", nil, func() { d.copySelected() }),
			widget.NewButtonWithIcon("Cut", nil, func() { d.cutSelected() }),
			widget.NewButtonWithIcon("Duplicate", nil, func() { d.duplicateSelected() }),
			widget.NewButtonWithIcon("Delete", nil, func() { d.deleteSelected() }),
		),
		hintLabel("Alignment/distribution operate on freely positioned (top-level) widgets sharing this selection."),
	)
}

// breadcrumbRow shows the ancestor path for quick navigation.
func (d *Designer) breadcrumbRow(n *model.WidgetNode) fyne.CanvasObject {
	ancestors := d.ancestorsOf(n)
	if len(ancestors) == 0 {
		return widget.NewLabel("")
	}
	objs := []fyne.CanvasObject{widget.NewLabel("Path:")}
	for _, a := range ancestors {
		anc := a
		objs = append(objs, widget.NewButton(displayNameShort(anc), func() { d.setSelected(anc) }))
	}
	return container.NewHBox(objs...)
}

func displayNameShort(n *model.WidgetNode) string {
	if n.Name != "" {
		return n.Name
	}
	return string(n.Type)
}

// nodeForm builds the property editor for a widget node.
func (d *Designer) nodeForm(n *model.WidgetNode) fyne.CanvasObject {
	spec := model.Spec(n.Type)
	items := []fyne.CanvasObject{
		boldLabel(spec.Label + "  (" + string(n.Type) + ")"),
	}
	if d.selectedNodes != nil && len(d.selectedNodes) > 1 {
		items = append(items, hintLabel(fmt.Sprintf("(+%d more selected)", len(d.selectedNodes)-1)))
	}
	if bc := d.breadcrumbRow(n); bc != nil {
		items = append(items, bc)
	}

	// Variable name (used in generated code).
	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder("e.g. titleLabel")
	nameEntry.SetText(n.Name)
	nameEntry.OnChanged = func(s string) {
		if n.Bool("locked", false) {
			return
		}
		d.pushHistory("rename:" + n.ID)
		n.Name = strings.TrimSpace(s)
		d.rebuildOutline()
		d.updateStatus()
	}
	items = append(items, labeledRow("Name", nameEntry))

	// Type-specific properties defined in the registry.
	section := ""
	for _, pd := range spec.Properties {
		if !d.matchesFilter(pd) {
			continue
		}
		pdSection := ""
		if strings.HasPrefix(pd.Key, "on") {
			pdSection = "Events"
		}
		if pdSection != "" && pdSection != section {
			items = append(items, widget.NewSeparator(), boldLabel(pdSection))
			section = pdSection
		}
		items = append(items, d.propertyEditor(n, pd))
	}

	// Layout: position (roots only) + explicit size (all widgets).
	items = append(items, widget.NewSeparator(), boldLabel("Layout"))
	if d.isRoot(n) {
		items = append(items,
			d.numRow(n, "X", n.X, func(f float64) { n.X = float32(f) }),
			d.numRow(n, "Y", n.Y, func(f float64) { n.Y = float32(f) }),
		)
	}
	items = append(items,
		d.numRow(n, "Width", n.W, func(f float64) { n.W = float32(f) }),
		d.numRow(n, "Height", n.H, func(f float64) { n.H = float32(f) }),
		hintLabel("Width/Height of 0 means “fit content”. Nested widgets with both dimensions set keep that exact size."),
	)

	// Generic state.
	items = append(items, widget.NewSeparator(), boldLabel("State"))
	items = append(items, d.propertyEditor(n, model.PropertyDef{Key: "hidden", Label: "Hidden", Kind: model.KindBool}))
	items = append(items, d.propertyEditor(n, model.PropertyDef{Key: "locked", Label: "Locked", Kind: model.KindBool}))
	if canDisableNode(n) {
		items = append(items, d.propertyEditor(n, model.PropertyDef{Key: "disabled", Label: "Disabled", Kind: model.KindBool}))
	}

	// Tree operations.
	items = append(items, widget.NewSeparator(), boldLabel("Tree"))
	parentBtn := widget.NewButton("Select Parent", func() { d.selectParent() })
	canvasBtn := widget.NewButton("Move to Canvas", func() { d.moveSelectedToCanvas() })
	if d.parentOf(n) == nil {
		parentBtn.Disable()
		canvasBtn.Disable()
	}
	upBtn := widget.NewButton("Move Up", func() { d.swapSelectedWithSibling(-1) })
	downBtn := widget.NewButton("Move Down", func() { d.swapSelectedWithSibling(1) })
	items = append(items, container.NewHBox(parentBtn, canvasBtn, upBtn, downBtn))
	if d.isRoot(n) {
		fwdBtn := widget.NewButton("Bring Forward", func() { d.bringSelectedForward() })
		backBtn := widget.NewButton("Send Backward", func() { d.sendSelectedBackward() })
		items = append(items, container.NewHBox(fwdBtn, backBtn))
	}
	items = append(items,
		hintLabel("Wrap this widget in a container:"),
		container.NewHBox(
			widget.NewButton("VBox", func() { d.wrapSelectedIn(model.TypeVBox) }),
			widget.NewButton("HBox", func() { d.wrapSelectedIn(model.TypeHBox) }),
			widget.NewButton("Grid", func() { d.wrapSelectedIn(model.TypeGrid) }),
			widget.NewButton("Card", func() { d.wrapSelectedIn(model.TypeCard) }),
		),
	)

	delBtn := widget.NewButtonWithIcon("Delete", nil, func() { d.deleteSelected() })
	dupBtn := widget.NewButtonWithIcon("Duplicate", nil, func() { d.duplicateSelected() })
	items = append(items,
		widget.NewSeparator(),
		container.NewHBox(dupBtn, delBtn),
	)

	return container.NewVBox(items...)
}

func (d *Designer) numRow(n *model.WidgetNode, label string, val float32, apply func(float64)) fyne.CanvasObject {
	e := widget.NewEntry()
	e.SetText(fmt.Sprintf("%g", val))
	e.OnChanged = func(s string) {
		if n.Bool("locked", false) {
			return
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			if f < 0 {
				f = 0
			}
			d.pushHistory("layout:" + label + ":" + n.ID)
			apply(f)
			d.canvas.rebuild()
			d.updateStatus()
		}
	}
	return labeledRow(label, e)
}

// propertyEditor builds the right editor widget for a property definition.
func (d *Designer) propertyEditor(n *model.WidgetNode, pd model.PropertyDef) fyne.CanvasObject {
	switch pd.Kind {
	case model.KindBool:
		cur := false
		if pd.Key == "text" {
			cur = n.Text != ""
		} else {
			cur = n.Bool(pd.Key, defBool(pd.Key))
		}
		chk := widget.NewCheck("", func(b bool) { d.applyProp(n, pd, "", b) })
		chk.SetChecked(cur)
		return labeledRow(pd.Label, chk)

	case model.KindNumber:
		e := widget.NewEntry()
		e.SetText(propNumberString(n, pd.Key))
		updating := false
		e.OnChanged = func(s string) {
			if !updating {
				d.applyProp(n, pd, s, false)
			}
		}
		step := stepForKey(n, pd.Key)
		applyDelta := func(delta float64) {
			cur, err := strconv.ParseFloat(strings.TrimSpace(e.Text), 64)
			if err != nil {
				cur = 0
			}
			next := fmt.Sprintf("%g", cur+delta)
			updating = true
			e.SetText(next)
			updating = false
			d.applyProp(n, pd, next, false)
		}
		minus := widget.NewButton("−", func() { applyDelta(-step) })
		plus := widget.NewButton("+", func() { applyDelta(step) })
		return labeledRow(pd.Label, container.NewHBox(e, minus, plus))

	case model.KindColor:
		return labeledRow(pd.Label, d.colorEditor(n, pd))

	case model.KindFile:
		return labeledRow(pd.Label, d.fileEditor(n, pd))

	case model.KindIcon:
		return labeledRow(pd.Label, d.iconEditor(n, pd))

	case model.KindSelect:
		sel := widget.NewSelect(pd.Options, func(s string) { d.applyProp(n, pd, s, false) })
		sel.SetSelected(propStringValue(n, pd.Key))
		return labeledRow(pd.Label, sel)

	case model.KindOptions:
		return labeledRow(pd.Label, d.optionsEditor(n, pd))

	default: // KindText
		e := widget.NewEntry()
		e.SetText(propStringValue(n, pd.Key))
		if strings.HasPrefix(pd.Key, "on") {
			info := widget.NewButton("?", func() { d.showEventInfo(n, pd) })
			e.OnChanged = func(s string) { d.applyProp(n, pd, s, false) }
			return d.eventEditor(n, pd, labeledRow(pd.Label, container.NewHBox(e, info)))
		}
		e.OnChanged = func(s string) { d.applyProp(n, pd, s, false) }
		return labeledRow(pd.Label, e)
	}
}

func stepForKey(n *model.WidgetNode, key string) float64 {
	switch key {
	case "value":
		if n.Type == model.TypeProgress {
			return 0.05
		}
	case "strokeWidth":
		return 0.5
	case "x1", "y1", "x2", "y2":
		return 5
	}
	return 1
}

func (d *Designer) colorEditor(n *model.WidgetNode, pd model.PropertyDef) fyne.CanvasObject {
	cur := propStringValue(n, pd.Key)
	e := widget.NewEntry()
	e.SetText(cur)
	preview := canvas.NewRectangle(model.ParseColor(cur, color.Black))
	preview.SetMinSize(fyne.NewSize(26, 22))
	updating := false
	e.OnChanged = func(s string) {
		if updating {
			return
		}
		d.applyProp(n, pd, s, false)
		preview.FillColor = model.ParseColor(s, color.Black)
		preview.Refresh()
	}
	pick := widget.NewButton("Pick", func() {
		dialog.ShowColorPicker(pd.Label, "Choose a color (stored as a hex value).", func(c color.Color) {
			if c == nil {
				return
			}
			nc := color.NRGBAModel.Convert(c).(color.NRGBA)
			hex := fmt.Sprintf("#%02X%02X%02X", nc.R, nc.G, nc.B)
			if nc.A != 255 {
				hex = fmt.Sprintf("#%02X%02X%02X%02X", nc.R, nc.G, nc.B, nc.A)
			}
			updating = true
			e.SetText(hex)
			updating = false
			d.applyProp(n, pd, hex, false)
			preview.FillColor = nc
			preview.Refresh()
		}, d.win)
	})
	return container.NewHBox(e, preview, pick)
}

func (d *Designer) fileEditor(n *model.WidgetNode, pd model.PropertyDef) fyne.CanvasObject {
	e := widget.NewEntry()
	e.SetText(propStringValue(n, pd.Key))
	updating := false
	e.OnChanged = func(s string) {
		if !updating {
			d.applyProp(n, pd, s, false)
		}
	}
	browse := widget.NewButton("Browse…", func() {
		dlg := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			defer r.Close()
			path := r.URI().Path()
			updating = true
			e.SetText(path)
			updating = false
			d.applyProp(n, pd, path, false)
		}, d.win)
		dlg.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".bmp"}))
		dlg.Show()
	})
	return container.NewHBox(e, browse)
}

func (d *Designer) iconEditor(n *model.WidgetNode, pd model.PropertyDef) fyne.CanvasObject {
	options := pd.Options
	if len(options) == 0 {
		options = model.IconNames
	}
	updating := false
	sel := widget.NewSelect(options, func(s string) {
		if !updating {
			d.applyProp(n, pd, s, false)
		}
	})
	sel.SetSelected(propStringValue(n, pd.Key))

	var dlg dialog.Dialog
	gridBtn := widget.NewButton("Grid", func() {
		buttons := []fyne.CanvasObject{}
		for _, name := range options {
			iconName := name
			buttons = append(buttons, widget.NewButtonWithIcon("", model.IconFromName(iconName), func() {
				updating = true
				sel.SetSelected(iconName)
				updating = false
				d.applyProp(n, pd, iconName, false)
				if dlg != nil {
					dlg.Hide()
				}
			}))
		}
		content := container.NewBorder(
			widget.NewLabel("Choose an icon"),
			nil, nil, nil,
			container.NewScroll(container.NewGridWithColumns(8, buttons...)),
		)
		dlg = dialog.NewCustom("Icon Picker", "Cancel", content, d.win)
		dlg.Resize(fyne.NewSize(560, 440))
		dlg.Show()
	})
	return container.NewHBox(sel, gridBtn)
}

func (d *Designer) optionsEditor(n *model.WidgetNode, pd model.PropertyDef) fyne.CanvasObject {
	e := widget.NewEntry()
	e.SetText(propStringValue(n, pd.Key))
	updating := false
	e.OnChanged = func(s string) {
		if !updating {
			d.applyProp(n, pd, s, false)
		}
	}
	edit := widget.NewButton("Edit…", func() {
		lines := widget.NewMultiLineEntry()
		opts := splitCSV(propStringValue(n, pd.Key))
		lines.SetText(strings.Join(opts, "\n"))
		var dlg dialog.Dialog
		save := widget.NewButtonWithIcon("Save Items", nil, func() {
			parts := strings.FieldsFunc(lines.Text, func(r rune) bool { return r == '\n' || r == '\r' })
			clean := make([]string, 0, len(parts))
			for _, p := range parts {
				if p = strings.TrimSpace(p); p != "" {
					clean = append(clean, p)
				}
			}
			joined := strings.Join(clean, ",")
			updating = true
			e.SetText(joined)
			updating = false
			d.applyProp(n, pd, joined, false)
			if dlg != nil {
				dlg.Hide()
			}
		})
		content := container.NewBorder(
			widget.NewLabel("One item per line:"),
			save, nil, nil, lines)
		dlg = dialog.NewCustom(pd.Label, "Cancel", content, d.win)
		dlg.Resize(fyne.NewSize(440, 360))
		dlg.Show()
	})
	return container.NewHBox(e, edit)
}

// eventEditor adds Action / Target / Text / Custom-code controls under an
// event's handler-name row. The chosen action is executed by the generated
// code and by the Live Preview (see nodeEventConfig). Target choices are
// filtered by action, and irrelevant fields are hidden.
func (d *Designer) eventEditor(n *model.WidgetNode, pd model.PropertyDef, handlerRow fyne.CanvasObject) fyne.CanvasObject {
	cfg := nodeEventConfig(n, pd.Key)

	actionPD := model.PropertyDef{Key: pd.Key + ".action", Label: pd.Label + " action"}
	// building guards against SetSelected firing OnChanged during the
	// rebuild below (which would loop forever).
	building := true
	actionSel := widget.NewSelect(eventActions, func(s string) {
		if building {
			return
		}
		d.applyProp(n, actionPD, s, false)
		d.rebuildInspector() // target filter / text row depend on the action
	})
	actionSel.SetSelected(cfg.Action)
	building = false
	actionRow := labeledRow("Action", actionSel)

	// Target widget picker, filtered to what the action can act on.
	labels := []string{"(none)"}
	ids := []string{""}
	selectedIdx := 0
	targetFound := cfg.TargetID == ""
	for _, tn := range flattenNodes(d.roots) {
		if tn.ID == cfg.TargetID {
			targetFound = true
		}
		if !eventTargetAllowed(cfg.Action, tn, d.roots) {
			continue
		}
		labels = append(labels, eventTargetLabel(tn))
		ids = append(ids, tn.ID)
		if tn.ID == cfg.TargetID {
			selectedIdx = len(labels) - 1
		}
	}
	targetPD := model.PropertyDef{Key: pd.Key + ".target", Label: pd.Label + " target"}
	var targetSel *widget.Select
	targetBuilding := true
	targetSel = widget.NewSelect(labels, func(string) {
		if targetBuilding {
			return
		}
		if idx := targetSel.SelectedIndex(); idx >= 0 && idx < len(ids) {
			d.applyProp(n, targetPD, ids[idx], false)
		}
	})
	if selectedIdx > 0 {
		targetSel.SetSelected(labels[selectedIdx])
	}
	targetBuilding = false

	rows := []fyne.CanvasObject{handlerRow, actionRow, labeledRow("Target", targetSel)}
	if !targetFound {
		rows = append(rows, widget.NewLabel("⚠ Target widget was deleted — pick a new one."))
	}
	if eventActionUsesText(cfg.Action) {
		textPD := model.PropertyDef{Key: pd.Key + ".text", Label: pd.Label + " text"}
		textEntry := widget.NewEntry()
		textEntry.SetText(cfg.Text)
		textEntry.SetPlaceHolder(eventTextHint(cfg.Action))
		textEntry.OnChanged = func(s string) { d.applyProp(n, textPD, s, false) }
		rows = append(rows, labeledRow("Text", textEntry))
	}
	codeBtn := widget.NewButton("Edit custom code…", func() { d.showEventCodeEditor(n, pd) })
	rows = append(rows, labeledRow("Custom code", codeBtn))

	return container.NewVBox(rows...)
}

// eventTargetAllowed reports whether tn is a meaningful target for the
// given action (ShowDialog → dialogs only, ShowScreen → top-level screens
// only, OpenURL/CopyToClipboard/QuitApp take no target, everything else
// anything except dialogs/menu bars).
func eventTargetAllowed(action string, tn *model.WidgetNode, roots []*model.WidgetNode) bool {
	switch action {
	case "ShowDialog":
		return tn.Type == model.TypeDialog
	case "ShowScreen":
		for _, r := range roots {
			if r == tn {
				return true
			}
		}
		return false
	case "OpenURL", "CopyToClipboard", "QuitApp", "None", "":
		return false
	default:
		return tn.Type != model.TypeDialog && tn.Type != model.TypeMainMenuBar
	}
}

// eventActionUsesText reports whether the action reads the Text field.
func eventActionUsesText(action string) bool {
	switch action {
	case "SetText", "SetProgress", "OpenURL", "CopyToClipboard":
		return true
	}
	return false
}

func eventTextHint(action string) string {
	switch action {
	case "SetProgress":
		return "Number, e.g. 0.75"
	case "OpenURL":
		return "URL, e.g. https://fyne.io"
	case "CopyToClipboard":
		return "Text to copy ({value} = event value)"
	default:
		return "Text ({value} = event value)"
	}
}

// showEventCodeEditor edits the optional multi-line Go snippet used as the
// handler body in exported code (overrides the preset action there).
func (d *Designer) showEventCodeEditor(n *model.WidgetNode, pd model.PropertyDef) {
	lines := widget.NewMultiLineEntry()
	lines.SetText(n.String(pd.Key+".code", ""))
	lines.SetPlaceHolder("// Go statements for the handler body.\n// Widget variable names from the design can be used directly;\n// \"value\" is the event parameter when the event has one.")
	var dlg dialog.Dialog
	save := widget.NewButtonWithIcon("Save Code", nil, func() {
		codePD := model.PropertyDef{Key: pd.Key + ".code", Label: pd.Label + " code"}
		d.applyProp(n, codePD, lines.Text, false)
		if dlg != nil {
			dlg.Hide()
		}
	})
	content := container.NewBorder(
		widget.NewLabel("Handler body (custom code overrides the preset action in exported code):"),
		save, nil, nil, lines)
	dlg = dialog.NewCustom(pd.Label+" — custom code", "Cancel", content, d.win)
	dlg.Resize(fyne.NewSize(560, 420))
	dlg.Show()
}

func eventTargetLabel(n *model.WidgetNode) string {
	display := n.Name
	if display == "" {
		display = n.Text
	}
	if display == "" {
		display = string(n.Type)
	}
	if runes := []rune(display); len(runes) > 22 {
		display = string(runes[:22]) + "…"
	}
	return fmt.Sprintf("%s (%s)", display, n.Type)
}

// previewActionSnippet renders the handler body the generator would emit
// for the node's current action config, for display in the event info.
func (d *Designer) previewActionSnippet(n *model.WidgetNode, cfg eventConfig, signature string) string {
	g := &CodeGen{names: map[string]string{}, dialogShows: map[string]string{}}
	if cfg.TargetID != "" {
		for _, tn := range flattenNodes(d.roots) {
			if tn.ID != cfg.TargetID {
				continue
			}
			v := tn.Name
			if v == "" || !isIdent(v) {
				v = "targetWidget"
			}
			g.names[cfg.TargetID] = v
			if tn.Type == model.TypeDialog {
				g.dialogShows[cfg.TargetID] = "show" + upperFirst(v)
			}
		}
	}
	paramType := strings.TrimSuffix(strings.TrimPrefix(signature, "func("), ")")
	decl := signature
	if paramType != "" {
		decl = "func(value " + paramType + ")"
	}
	return decl + " {\n" + g.actionBody(cfg, paramType) + "}"
}

func (d *Designer) showEventInfo(n *model.WidgetNode, pd model.PropertyDef) {
	sig := eventSignature(n, pd.Key)
	name := defaultHandlerName(n, pd.Key)
	cfg := nodeEventConfig(n, pd.Key)
	preview := ""
	if strings.TrimSpace(cfg.Code) != "" {
		preview = "\n\nCustom code body:\n" + indentCode(cfg.Code)
	} else if cfg.Action != "" && cfg.Action != "None" {
		preview = "\n\nAction: " + cfg.Action + "\nGenerated body:\n" + d.previewActionSnippet(n, cfg, sig)
	}
	msg := fmt.Sprintf("Generated handler:\n\n%s := %s%s\n\nLeave the field blank for an auto-generated TODO handler, or type a valid Go identifier to use your own function variable with this name.\n\nOr pick an Action below the handler name to make the exported code (and the Live Preview) perform it automatically.", name, sig, preview)
	dialog.ShowInformation("Event: "+pd.Label, msg, d.win)
}

func eventSignature(n *model.WidgetNode, key string) string {
	switch n.Type {
	case model.TypeCheck:
		return "func(bool)"
	case model.TypeRadio, model.TypeSelect, model.TypeEntry, model.TypePassword, model.TypeMultiline:
		return "func(string)"
	case model.TypeDateEntry:
		return "func(*time.Time)"
	case model.TypeSlider:
		if key == "onChangeEnded" {
			return "func(float64)"
		}
		return "func(float64)"
	case model.TypeTree:
		return "func(widget.TreeNodeID)"
	case model.TypeList:
		return "func(widget.ListItemID)"
	case model.TypeTable:
		return "func(widget.TableCellID)"
	case model.TypeTabs:
		return "func(*container.TabItem)"
	default:
		return "func()"
	}
}

func defaultHandlerName(n *model.WidgetNode, key string) string {
	suffix := "Tapped"
	switch {
	case key == "onChanged":
		suffix = "Changed"
	case key == "onChangeEnded":
		suffix = "ChangeEnded"
	case key == "onSelected":
		suffix = "Selected"
	}
	base := n.Name
	if base == "" {
		base = string(n.Type) + "1"
	}
	if base != "" {
		base = strings.ToUpper(base[:1]) + base[1:]
	}
	return "on" + base + suffix
}

// applyProp writes a changed property into the model and refreshes the
// canvas + outline (but not the inspector, so typing keeps focus).
func (d *Designer) applyProp(n *model.WidgetNode, pd model.PropertyDef, sval string, bval bool) {
	if n == nil {
		return
	}
	if n.Bool("locked", false) && pd.Key != "locked" {
		return
	}
	// Validate / no-op check before recording history.
	switch {
	case pd.Key == "text":
		if n.Text == sval {
			return
		}
	case pd.Kind == model.KindBool:
		if n.Bool(pd.Key, defBool(pd.Key)) == bval {
			return
		}
	case pd.Kind == model.KindNumber:
		f, err := strconv.ParseFloat(strings.TrimSpace(sval), 64)
		if err != nil {
			return
		}
		if pd.Key == "columns" || pd.Key == "rows" || pd.Key == "cols" {
			if n.Int(pd.Key, int(defNum(n, pd.Key))) == int(f) {
				return
			}
		} else if n.Float(pd.Key, defNum(n, pd.Key)) == f {
			return
		}
	default:
		if propStringValue(n, pd.Key) == sval {
			return
		}
	}

	d.pushHistory("prop:" + n.ID + ":" + pd.Key)
	switch {
	case pd.Key == "text":
		n.Text = sval
	case pd.Kind == model.KindBool:
		n.SetBool(pd.Key, bval)
	case pd.Kind == model.KindNumber:
		f, _ := strconv.ParseFloat(strings.TrimSpace(sval), 64)
		if pd.Key == "columns" || pd.Key == "rows" || pd.Key == "cols" {
			if f < 1 {
				f = 1
			}
			n.SetInt(pd.Key, int(f))
		} else {
			n.SetFloat(pd.Key, f)
		}
	default:
		n.SetString(pd.Key, sval)
	}
	d.canvas.rebuild()
	d.rebuildOutline()
	d.updateStatus()
}

func propStringValue(n *model.WidgetNode, key string) string {
	if key == "text" {
		return n.Text
	}
	return n.String(key, defStr(n, key))
}

func propNumberString(n *model.WidgetNode, key string) string {
	if key == "columns" {
		return strconv.Itoa(n.Int(key, 2))
	}
	if key == "rows" {
		return strconv.Itoa(n.Int(key, 4))
	}
	if key == "cols" {
		return strconv.Itoa(n.Int(key, 3))
	}
	return fmt.Sprintf("%g", n.Float(key, defNum(n, key)))
}

func defStr(n *model.WidgetNode, key string) string {
	switch key {
	case "options":
		if n.Type == model.TypeList {
			return "Item A,Item B,Item C"
		}
		return "Option A,Option B"
	case "icon":
		if n.Type == model.TypeButton {
			return "None"
		}
		return "Home"
	case "alignment":
		if n.Type == model.TypeButton {
			return "Center"
		}
		return "Leading"
	case "wrap":
		return "None"
	case "truncation":
		return "Ellipsis"
	case "importance":
		return "Medium"
	case "iconPlacement":
		return "Leading"
	case "orientation":
		return "Horizontal"
	case "fillMode":
		return "Contain"
	case "location":
		return "Top"
	case "url":
		return "https://fyne.io"
	case "fillColor":
		return "Primary"
	case "strokeColor":
		if n.Type == model.TypeLine {
			return "Foreground"
		}
		return "Transparent"
	case "color":
		return "Foreground"
	default:
		return ""
	}
}

func defNum(n *model.WidgetNode, key string) float64 {
	switch key {
	case "min":
		return 0
	case "max":
		return 100
	case "value":
		if n.Type == model.TypeSlider {
			return 50
		}
		return 0.3
	case "step":
		return 1
	case "columns":
		return 2
	case "rows":
		return 4
	case "cols":
		return 3
	case "textSize":
		return 16
	case "strokeWidth":
		if n.Type == model.TypeLine {
			return 1
		}
		return 0
	case "x2":
		return 140
	case "y2":
		return 90
	}
	return 0
}

func defBool(key string) bool { return false }
