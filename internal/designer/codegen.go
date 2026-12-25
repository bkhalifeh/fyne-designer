package designer

import (
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"

	"github.com/example/fynedesigner/internal/model"
)

// ExportMode selects what GenerateCodeMode produces.
type ExportMode int

const (
	// ExportComplete generates a runnable package main with main().
	ExportComplete ExportMode = iota
	// ExportUIFile generates only the makeUI() builder (ui.go style).
	ExportUIFile
	// ExportSplitHandlers generates a complete program plus a separate
	// handlers.go file declaring the event handler variables.
	ExportSplitHandlers
)

// indentCode indents a user-written handler snippet for embedding as a
// function body (one tab per line, blank lines kept blank).
func indentCode(code string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(code, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			b.WriteString("\n")
		} else {
			b.WriteString("\t" + line + "\n")
		}
	}
	return b.String()
}

// pendingHandler is a handler assignment deferred until all widgets are
// created, so its body may reference any widget variable.
type pendingHandler struct {
	varName string
	literal string // full func literal text
}

// CodeGen accumulates generated Go source for a designed UI.
type CodeGen struct {
	body      strings.Builder
	top       strings.Builder // package-level declarations (dialog show funcs, main menus)
	names     map[string]string
	counter   map[model.WidgetType]int
	rootIDs   map[string]bool
	usedNames map[string]bool
	handlers  map[string]bool // signature + var name already declared

	usedApp  bool
	usedFyne bool
	usedW    bool
	usedC    bool
	usedL    bool
	usedCanv bool
	usedTh   bool
	usedStr  bool
	usedCol  bool
	usedURL  bool
	usedTime bool
	usedDlg  bool
	usedErr  bool
	usedFmt  bool

	dialogShows   map[string]string // dialog node ID -> package-level show func var
	pending       []pendingHandler  // handler assignments emitted at end of makeUI
	splitHandlers bool
	handlerDecls  []string // declaration blocks for handlers.go (split mode)
}

// GenerateCode turns the top-level node list into a complete, runnable Fyne
// program (package main with a makeUI() builder).
func GenerateCode(nodes []*model.WidgetNode, winW, winH float32) string {
	return generateCode(nodes, winW, winH, "Fyne App", "", ExportComplete)
}

// GenerateCodeForProject is GenerateCode with a window title and custom code.
func GenerateCodeForProject(nodes []*model.WidgetNode, winW, winH float32, title, customCode string) string {
	return generateCode(nodes, winW, winH, title, customCode, ExportComplete)
}

// GenerateCodeMode generates either a complete program or a UI-only file.
func GenerateCodeMode(nodes []*model.WidgetNode, winW, winH float32, title, customCode string, mode ExportMode) string {
	if mode == ExportSplitHandlers {
		ui, _ := generateCodeFull(nodes, winW, winH, title, customCode, ExportComplete, true)
		return ui
	}
	return generateCode(nodes, winW, winH, title, customCode, mode)
}

// GenerateCodeSplit generates a complete program plus a handlers.go file
// declaring the event handler variables (implement them there).
func GenerateCodeSplit(nodes []*model.WidgetNode, winW, winH float32, title, customCode string) (ui string, handlers string) {
	return generateCodeFull(nodes, winW, winH, title, customCode, ExportComplete, true)
}

func generateCode(nodes []*model.WidgetNode, winW, winH float32, title, customCode string, mode ExportMode) string {
	ui, _ := generateCodeFull(nodes, winW, winH, title, customCode, mode, false)
	return ui
}

func generateCodeFull(nodes []*model.WidgetNode, winW, winH float32, title, customCode string, mode ExportMode, splitHandlers bool) (string, string) {
	g := &CodeGen{
		names:         map[string]string{},
		counter:       map[model.WidgetType]int{},
		rootIDs:       map[string]bool{},
		usedNames:     map[string]bool{},
		handlers:      map[string]bool{},
		dialogShows:   map[string]string{},
		splitHandlers: splitHandlers,
	}
	g.usedFyne = true
	g.usedApp = mode == ExportComplete
	if title == "" {
		title = "Fyne App"
	}
	for _, n := range nodes {
		g.rootIDs[n.ID] = true
	}
	// Pre-assign every widget variable name (top-down, the same order emit
	// used historically) so event handler bodies can reference any widget,
	// including ones emitted later. Dialog show functions are package-level
	// variables declared here too.
	var prescan func(n *model.WidgetNode)
	prescan = func(n *model.WidgetNode) {
		if g.names[n.ID] == "" {
			g.names[n.ID] = g.varName(n)
		}
		if n.Type == model.TypeDialog {
			sv := g.uniqueName("show" + upperFirst(g.names[n.ID]))
			g.dialogShows[n.ID] = sv
			g.top.WriteString(fmt.Sprintf("var %s func()\n\n", sv))
		}
		for _, c := range n.Children {
			prescan(c)
		}
	}
	for _, n := range nodes {
		prescan(n)
	}
	for _, n := range nodes {
		g.emit(n)
	}
	for _, ph := range g.pending {
		g.body.WriteString(fmt.Sprintf("%s = %s\n", ph.varName, ph.literal))
	}

	if strings.TrimSpace(customCode) != "" {
		g.body.WriteString("// BEGIN CUSTOM CODE (from Fyne Designer window settings)\n")
		g.body.WriteString(strings.TrimSpace(customCode) + "\n")
		g.body.WriteString("// END CUSTOM CODE\n")
	}

	if len(nodes) == 1 {
		name := g.names[nodes[0].ID]
		if nodes[0].W > 0 && nodes[0].H > 0 {
			g.body.WriteString(fmt.Sprintf("%s.Resize(fyne.NewSize(%g, %g))\n", name, nodes[0].W, nodes[0].H))
		}
		g.body.WriteString("return " + name + "\n")
	} else {
		g.usedC = true
		g.body.WriteString("content := container.NewWithoutLayout()\n")
		for _, n := range nodes {
			name := g.names[n.ID]
			g.body.WriteString(fmt.Sprintf("%s.Move(fyne.NewPos(%g, %g))\n", name, n.X, n.Y))
			if n.W > 0 && n.H > 0 {
				g.body.WriteString(fmt.Sprintf("%s.Resize(fyne.NewSize(%g, %g))\n", name, n.W, n.H))
			}
			g.body.WriteString("content.Add(" + name + ")\n")
		}
		g.body.WriteString("return content\n")
	}

	raw := g.header(int(winW), int(winH), title, mode) + g.top.String() + "func makeUI() fyne.CanvasObject {\n" + g.body.String() + "}\n"
	ui := raw
	if formatted, err := format.Source([]byte(raw)); err == nil {
		ui = string(formatted)
	}
	if !splitHandlers {
		return ui, ""
	}
	handlers := g.handlersFile()
	if formatted, err := format.Source([]byte(handlers)); err == nil {
		handlers = string(formatted)
	}
	return ui, handlers
}

// handlersFile renders the split-mode handlers.go content from the
// declarations collected while emitting widgets.
func (g *CodeGen) handlersFile() string {
	var b strings.Builder
	b.WriteString("// Code generated by Fyne Designer. DO NOT EDIT.\n")
	b.WriteString("// Event handler declarations. Implement these functions in this file;\n")
	b.WriteString("// handlers with a configured action are assigned in makeUI() instead.\n")
	b.WriteString("package main\n\n")
	var imps []string
	joined := strings.Join(g.handlerDecls, "\n")
	if strings.Contains(joined, "fyne.") {
		imps = append(imps, "\t\"fyne.io/fyne/v2\"")
	}
	if strings.Contains(joined, "widget.") {
		imps = append(imps, "\t\"fyne.io/fyne/v2/widget\"")
	}
	if strings.Contains(joined, "time.") {
		imps = append(imps, "\t\"time\"")
	}
	if len(imps) > 0 {
		b.WriteString("import (\n" + strings.Join(imps, "\n") + "\n)\n\n")
	}
	for _, decl := range g.handlerDecls {
		b.WriteString(decl + "\n\n")
	}
	return b.String()
}

func (g *CodeGen) header(w, h int, title string, mode ExportMode) string {
	imps := []string{`	"fyne.io/fyne/v2"`}
	if g.usedApp {
		imps = append(imps, `	"fyne.io/fyne/v2/app"`)
	}
	if g.usedCol {
		imps = append(imps, `	"image/color"`)
	}
	if g.usedURL {
		imps = append(imps, `	"net/url"`)
	}
	if g.usedStr {
		imps = append(imps, `	"strconv"`)
	}
	if g.usedTime {
		imps = append(imps, `	"time"`)
	}
	if g.usedDlg {
		imps = append(imps, `	"fyne.io/fyne/v2/dialog"`)
	}
	if g.usedErr {
		imps = append(imps, `	"errors"`)
	}
	if g.usedFmt {
		imps = append(imps, `	"fmt"`)
	}
	if g.usedW {
		imps = append(imps, `	"fyne.io/fyne/v2/widget"`)
	}
	if g.usedC {
		imps = append(imps, `	"fyne.io/fyne/v2/container"`)
	}
	if g.usedL {
		imps = append(imps, `	"fyne.io/fyne/v2/layout"`)
	}
	if g.usedCanv {
		imps = append(imps, `	"fyne.io/fyne/v2/canvas"`)
	}
	if g.usedTh {
		imps = append(imps, `	"fyne.io/fyne/v2/theme"`)
	}
	head := fmt.Sprintf(`// Code generated by Fyne Designer. DO NOT EDIT.
package main

import (
%s
)

`, strings.Join(imps, "\n"))
	if mode == ExportUIFile {
		return head
	}
	return head + fmt.Sprintf(`func main() {
	a := app.NewWithID("com.example.fyneapp")
	w := a.NewWindow(%s)
	w.SetContent(makeUI())
	w.Resize(fyne.NewSize(%d, %d))
	w.ShowAndRun()
}

`, q(title), w, h)
}

// uniqueName returns base, or base2/base3... if already used.
func (g *CodeGen) uniqueName(base string) string {
	name := base
	for i := 2; g.usedNames[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	g.usedNames[name] = true
	return name
}

// varName returns a Go identifier for the node, deriving it from the user
// supplied Name or falling back to a type-based counter.
func (g *CodeGen) varName(n *model.WidgetNode) string {
	if n.Name != "" && isIdent(n.Name) {
		return g.uniqueName(n.Name)
	}
	g.counter[n.Type]++
	base := strings.ToLower(string(n.Type))
	base = strings.TrimPrefix(base, "type")
	return g.uniqueName(base + strconv.Itoa(g.counter[n.Type]))
}

// handler declares (once) and returns the named handler variable for an
// event. When the node has an action configured for the event (see
// nodeEventConfig), the handler body implements that action; otherwise it
// is a TODO stub — or, in split mode, a package-level declaration in
// handlers.go for the user to implement.
func (g *CodeGen) handler(n *model.WidgetNode, widgetVar, key, signature, suffix string) string {
	desired := strings.TrimSpace(n.String(key, ""))
	varName := desired
	if !isIdent(varName) {
		varName = "on" + upperFirst(widgetVar) + suffix
	}
	// Resolve collisions.
	for {
		sigKey := signature + "\x00" + varName
		if g.handlers[sigKey] {
			return varName
		}
		if !g.usedNames[varName] {
			break
		}
		varName += "2"
	}
	g.usedNames[varName] = true
	g.handlers[signature+"\x00"+varName] = true

	cfg := nodeEventConfig(n, key)
	hasAction := cfg.Action != "" && cfg.Action != "None"
	hasCustom := strings.TrimSpace(cfg.Code) != ""
	paramType := strings.TrimSuffix(strings.TrimPrefix(signature, "func("), ")")
	declSig := signature
	if (hasAction || hasCustom) && paramType != "" {
		declSig = "func(value " + paramType + ")"
	}

	if g.splitHandlers {
		comment := fmt.Sprintf("// %s handles the %s event of %s.", varName, key, widgetVar)
		g.handlerDecls = append(g.handlerDecls, comment+"\nvar "+varName+" "+signature)
	} else {
		g.body.WriteString(fmt.Sprintf("var %s %s\n", varName, signature))
	}
	if hasCustom {
		lit := fmt.Sprintf("%s {\n%s}", declSig, indentCode(cfg.Code))
		g.pending = append(g.pending, pendingHandler{varName: varName, literal: lit})
	} else if hasAction {
		lit := fmt.Sprintf("%s {\n%s}", declSig, g.actionBody(cfg, paramType))
		g.pending = append(g.pending, pendingHandler{varName: varName, literal: lit})
	} else if !g.splitHandlers {
		lit := fmt.Sprintf("%s {\n\t// TODO: implement the %s handler for %s.\n}", signature, key, widgetVar)
		g.pending = append(g.pending, pendingHandler{varName: varName, literal: lit})
	}
	return varName
}

// actionBody renders the statements implementing a configured event action.
func (g *CodeGen) actionBody(cfg eventConfig, paramType string) string {
	hasValue := paramType != ""
	targetVar := g.names[cfg.TargetID]
	todo := func(msg string) string { return "\t// TODO: " + msg + "\n" }
	switch cfg.Action {
	case "ShowDialog":
		if sv, ok := g.dialogShows[cfg.TargetID]; ok && sv != "" {
			return "\t" + sv + "()\n"
		}
		return todo("pick a Dialog widget as the target for this event.")
	case "ShowWidget", "HideWidget", "ToggleWidget", "EnableWidget", "DisableWidget", "SetText", "SetProgress", "FocusWidget", "RefreshWidget", "ShowScreen":
		if targetVar == "" {
			return todo("pick a target widget for this event action.")
		}
	}
	switch cfg.Action {
	case "ShowWidget":
		return "\t" + targetVar + ".Show()\n"
	case "HideWidget":
		return "\t" + targetVar + ".Hide()\n"
	case "ToggleWidget":
		return "\tif " + targetVar + ".Visible() {\n\t\t" + targetVar + ".Hide()\n\t} else {\n\t\t" + targetVar + ".Show()\n\t}\n"
	case "EnableWidget":
		return "\tif dis, ok := any(" + targetVar + ").(fyne.Disableable); ok {\n\t\tdis.Enable()\n\t}\n"
	case "DisableWidget":
		return "\tif dis, ok := any(" + targetVar + ").(fyne.Disableable); ok {\n\t\tdis.Disable()\n\t}\n"
	case "SetText":
		return "\tif t, ok := any(" + targetVar + ").(interface{ SetText(string) }); ok {\n\t\tt.SetText(" + g.textValueExpr(cfg.Text, hasValue, paramType) + ")\n\t}\n"
	case "SetProgress":
		v, err := strconv.ParseFloat(strings.TrimSpace(cfg.Text), 64)
		if err != nil {
			v = 0
		}
		return "\tif t, ok := any(" + targetVar + ").(interface{ SetValue(float64) }); ok {\n\t\tt.SetValue(" + strconv.FormatFloat(v, 'g', -1, 64) + ")\n\t}\n"
	case "OpenURL":
		g.usedURL = true
		return "\tif u, err := url.Parse(" + q(cfg.Text) + "); err == nil {\n\t\t_ = fyne.CurrentApp().OpenURL(u)\n\t}\n"
	case "FocusWidget":
		return "\tif foc, ok := any(" + targetVar + ").(fyne.Focusable); ok {\n\t\tif ws := fyne.CurrentApp().Driver().AllWindows(); len(ws) > 0 {\n\t\t\tws[0].Canvas().Focus(foc)\n\t\t}\n\t}\n"
	case "CopyToClipboard":
		return "\tfyne.CurrentApp().Clipboard().SetContent(" + g.textValueExpr(cfg.Text, hasValue, paramType) + ")\n"
	case "RefreshWidget":
		return "\t" + targetVar + ".Refresh()\n"
	case "ShowScreen":
		return "\tif ws := fyne.CurrentApp().Driver().AllWindows(); len(ws) > 0 {\n\t\tws[0].SetContent(" + targetVar + ")\n\t}\n"
	case "QuitApp":
		return "\tfyne.CurrentApp().Quit()\n"
	}
	return todo("implement the " + cfg.Action + " action.")
}

// textValueExpr renders cfg.Text as a Go string expression, substituting
// the handler's "value" parameter wherever the literal text "{value}"
// appears (e.g. Entry onChanged → label SetText("{value}")).
func (g *CodeGen) textValueExpr(text string, hasValue bool, paramType string) string {
	if !strings.Contains(text, "{value}") {
		return q(text)
	}
	if !hasValue {
		return q(strings.ReplaceAll(text, "{value}", ""))
	}
	valueExpr := "value"
	if paramType != "string" {
		// Non-string event values (bool, float64, IDs, *time.Time, ...)
		// need converting before they can join a string.
		valueExpr = "fmt.Sprint(value)"
		g.usedFmt = true
	}
	parts := strings.Split(text, "{value}")
	var segs []string
	for i, part := range parts {
		if part != "" {
			segs = append(segs, q(part))
		}
		if i < len(parts)-1 {
			segs = append(segs, valueExpr)
		}
	}
	if len(segs) == 0 {
		return q("")
	}
	return strings.Join(segs, " + ")
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (g *CodeGen) comment(n *model.WidgetNode, name string) {
	label := ""
	if n.Name != "" {
		label = " " + n.Name
	}
	g.body.WriteString(fmt.Sprintf("// %s (%s%s)\n", name, n.Type, label))
}

func (g *CodeGen) emit(n *model.WidgetNode) string {
	name := g.names[n.ID]
	if name == "" {
		name = g.varName(n)
		g.names[n.ID] = name
	}

	var childVars []string
	for _, c := range n.Children {
		childVars = append(childVars, g.emit(c))
	}
	g.comment(n, name)

	switch n.Type {
	case model.TypeLabel:
		g.usedW = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewLabelWithStyle(%s, %s, %s)\n", name, q(n.Text), alignExpr(n.String("alignment", "Leading")), styleExpr(n)))
		g.body.WriteString(fmt.Sprintf("%s.Wrapping = %s\n", name, wrapExpr(n.String("wrap", "None"))))
		g.body.WriteString(fmt.Sprintf("%s.Truncation = %s\n", name, truncExpr(n.String("truncation", "Ellipsis"))))
		if imp := n.String("importance", "Medium"); imp != "Medium" && imp != "" {
			g.body.WriteString(fmt.Sprintf("%s.Importance = %s\n", name, importanceExpr(imp)))
		}
		if n.Bool("selectable", false) {
			g.body.WriteString(fmt.Sprintf("%s.Selectable = true\n", name))
		}
	case model.TypeButton:
		g.usedW = true
		h := g.handler(n, name, "onTapped", "func()", "Tapped")
		icon := n.String("icon", "None")
		if icon != "" && icon != "None" {
			g.usedTh = true
			g.body.WriteString(fmt.Sprintf("%s := widget.NewButtonWithIcon(%s, %s, %s)\n", name, q(n.Text), themeExpr(icon), h))
		} else {
			g.body.WriteString(fmt.Sprintf("%s := widget.NewButton(%s, %s)\n", name, q(n.Text), h))
		}
		if imp := n.String("importance", "Medium"); imp != "Medium" && imp != "" {
			g.body.WriteString(fmt.Sprintf("%s.Importance = %s\n", name, importanceExpr(imp)))
		}
		if al := n.String("alignment", "Center"); al != "Center" && al != "" {
			g.body.WriteString(fmt.Sprintf("%s.Alignment = %s\n", name, buttonAlignExpr(al)))
		}
		if ip := n.String("iconPlacement", "Leading"); ip == "Trailing" {
			g.body.WriteString(fmt.Sprintf("%s.IconPlacement = %s\n", name, "widget.ButtonIconTrailingText"))
		}
	case model.TypeEntry, model.TypePassword, model.TypeMultiline:
		g.usedW = true
		ctor := "widget.NewEntry()"
		if n.Type == model.TypePassword {
			ctor = "widget.NewPasswordEntry()"
		}
		if n.Type == model.TypeMultiline {
			ctor = "widget.NewMultiLineEntry()"
		}
		g.body.WriteString(fmt.Sprintf("%s := %s\n", name, ctor))
		if n.Text != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetText(%s)\n", name, q(n.Text)))
		}
		if ph := n.String("placeholder", ""); ph != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetPlaceHolder(%s)\n", name, q(ph)))
		}
		if _, has := n.Props["onChanged"]; has || true {
			h := g.handler(n, name, "onChanged", "func(string)", "Changed")
			g.body.WriteString(fmt.Sprintf("%s.OnChanged = %s\n", name, h))
		}
	case model.TypeDateEntry:
		g.usedW = true
		g.usedTime = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewDateEntry()\n", name))
		if n.Text != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetText(%s)\n", name, q(n.Text)))
		}
		if ph := n.String("placeholder", ""); ph != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetPlaceHolder(%s)\n", name, q(ph)))
		}
		h := g.handler(n, name, "onChanged", "func(*time.Time)", "Changed")
		g.body.WriteString(fmt.Sprintf("%s.OnChanged = %s\n", name, h))
	case model.TypeCheck:
		g.usedW = true
		h := g.handler(n, name, "onChanged", "func(bool)", "Changed")
		g.body.WriteString(fmt.Sprintf("%s := widget.NewCheck(%s, %s)\n", name, q(n.Text), h))
		if n.Bool("checked", false) {
			g.body.WriteString(fmt.Sprintf("%s.SetChecked(true)\n", name))
		}
	case model.TypeRadio:
		g.usedW = true
		h := g.handler(n, name, "onChanged", "func(string)", "Changed")
		g.body.WriteString(fmt.Sprintf("%s := widget.NewRadioGroup(%s, %s)\n", name, optionsLiteral(n.String("options", "Option A,Option B")), h))
		if sel := n.String("selected", ""); sel != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetSelected(%s)\n", name, q(sel)))
		}
	case model.TypeSelect:
		g.usedW = true
		h := g.handler(n, name, "onChanged", "func(string)", "Changed")
		g.body.WriteString(fmt.Sprintf("%s := widget.NewSelect(%s, %s)\n", name, optionsLiteral(n.String("options", "Option A,Option B")), h))
		if ph := n.String("placeholder", ""); ph != "" {
			g.body.WriteString(fmt.Sprintf("%s.PlaceHolder = %s\n", name, q(ph)))
		}
		if sel := n.String("selected", ""); sel != "" {
			g.body.WriteString(fmt.Sprintf("%s.SetSelected(%s)\n", name, q(sel)))
		}
	case model.TypeSlider:
		g.usedW = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewSlider(%g, %g)\n", name, n.Float("min", 0), n.Float("max", 100)))
		if step := n.Float("step", 1); step != 1 && step > 0 {
			g.body.WriteString(fmt.Sprintf("%s.Step = %g\n", name, step))
		}
		if n.String("orientation", "Horizontal") == "Vertical" {
			g.body.WriteString(fmt.Sprintf("%s.Orientation = widget.Vertical\n", name))
		}
		g.body.WriteString(fmt.Sprintf("%s.SetValue(%g)\n", name, n.Float("value", 50)))
		h1 := g.handler(n, name, "onChanged", "func(float64)", "Changed")
		g.body.WriteString(fmt.Sprintf("%s.OnChanged = %s\n", name, h1))
		h2 := g.handler(n, name, "onChangeEnded", "func(float64)", "ChangeEnded")
		g.body.WriteString(fmt.Sprintf("%s.OnChangeEnded = %s\n", name, h2))
	case model.TypeProgress:
		g.usedW = true
		if n.Bool("infinite", false) {
			g.body.WriteString(fmt.Sprintf("%s := widget.NewProgressBarInfinite()\n", name))
		} else {
			g.body.WriteString(fmt.Sprintf("%s := widget.NewProgressBar()\n", name))
			g.body.WriteString(fmt.Sprintf("%s.SetValue(%g)\n", name, n.Float("value", 0.3)))
		}
	case model.TypeIcon:
		g.usedW = true
		g.usedTh = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewIcon(%s)\n", name, themeExpr(n.String("icon", "Home"))))
	case model.TypeImage:
		g.usedCanv = true
		src := n.String("source", "")
		if src != "" {
			g.body.WriteString(fmt.Sprintf("%s := canvas.NewImageFromFile(%s)\n", name, q(src)))
		} else {
			g.usedTh = true
			g.body.WriteString(fmt.Sprintf("%s := canvas.NewImageFromResource(%s)\n", name, "theme.FyneLogo()"))
		}
		g.body.WriteString(fmt.Sprintf("%s.FillMode = %s\n", name, fillExpr(n.String("fillMode", "Contain"))))
	case model.TypeHyperlink:
		g.usedW = true
		g.usedURL = true
		urlVar := g.uniqueName(name + "URL")
		g.body.WriteString(fmt.Sprintf("%s, _ := url.Parse(%s)\n", urlVar, q(n.String("url", "https://fyne.io"))))
		g.body.WriteString(fmt.Sprintf("%s := widget.NewHyperlink(%s, %s)\n", name, q(n.Text), urlVar))
		h := g.handler(n, name, "onTapped", "func()", "Tapped")
		g.body.WriteString(fmt.Sprintf("%s.OnTapped = %s\n", name, h))
	case model.TypeSeparator:
		g.usedW = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewSeparator()\n", name))
	case model.TypeSpacer:
		g.usedL = true
		g.body.WriteString(fmt.Sprintf("%s := layout.NewSpacer()\n", name))
	case model.TypeRectangle:
		g.usedCanv = true
		g.body.WriteString(fmt.Sprintf("%s := canvas.NewRectangle(%s)\n", name, g.colorExpr(n.String("fillColor", "Primary"))))
		if sw := float32(n.Float("strokeWidth", 0)); sw > 0 {
			g.body.WriteString(fmt.Sprintf("%s.StrokeColor = %s\n", name, g.colorExpr(n.String("strokeColor", "Transparent"))))
			g.body.WriteString(fmt.Sprintf("%s.StrokeWidth = %g\n", name, sw))
		}
		if cr := n.Float("cornerRadius", 0); cr > 0 {
			g.body.WriteString(fmt.Sprintf("%s.CornerRadius = %g\n", name, cr))
		}
	case model.TypeCircle:
		g.usedCanv = true
		g.body.WriteString(fmt.Sprintf("%s := canvas.NewCircle(%s)\n", name, g.colorExpr(n.String("fillColor", "Primary"))))
		if sw := float32(n.Float("strokeWidth", 0)); sw > 0 {
			g.body.WriteString(fmt.Sprintf("%s.StrokeColor = %s\n", name, g.colorExpr(n.String("strokeColor", "Transparent"))))
			g.body.WriteString(fmt.Sprintf("%s.StrokeWidth = %g\n", name, sw))
		}
	case model.TypeLine:
		g.usedCanv = true
		g.body.WriteString(fmt.Sprintf("%s := canvas.NewLine(%s)\n", name, g.colorExpr(n.String("strokeColor", "Foreground"))))
		g.body.WriteString(fmt.Sprintf("%s.StrokeWidth = %g\n", name, n.Float("strokeWidth", 1)))
		g.body.WriteString(fmt.Sprintf("%s.Position1 = fyne.NewPos(%g, %g)\n", name, n.Float("x1", 0), n.Float("y1", 0)))
		g.body.WriteString(fmt.Sprintf("%s.Position2 = fyne.NewPos(%g, %g)\n", name, n.Float("x2", 140), n.Float("y2", 90)))
	case model.TypeCanvasText:
		g.usedCanv = true
		g.body.WriteString(fmt.Sprintf("%s := canvas.NewText(%s, %s)\n", name, q(n.Text), g.colorExpr(n.String("color", "Foreground"))))
		g.body.WriteString(fmt.Sprintf("%s.TextSize = %g\n", name, n.Float("textSize", 16)))
		g.body.WriteString(fmt.Sprintf("%s.TextStyle = %s\n", name, styleExpr(n)))
		g.body.WriteString(fmt.Sprintf("%s.Alignment = %s\n", name, alignExpr(n.String("alignment", "Leading"))))
	case model.TypeCustom:
		if ctor := strings.TrimSpace(n.String("constructor", "")); ctor != "" {
			g.body.WriteString(fmt.Sprintf("%s := %s\n", name, ctor))
		} else {
			g.usedW = true
			label := n.Text
			if label == "" {
				label = "Custom widget"
			}
			g.body.WriteString(fmt.Sprintf("%s := widget.NewLabel(%s)\n", name, q(label)))
		}
	case model.TypeVBox:
		g.usedC = true
		g.body.WriteString(fmt.Sprintf("%s := container.NewVBox(%s)\n", name, strings.Join(childVars, ", ")))
	case model.TypeHBox:
		g.usedC = true
		g.body.WriteString(fmt.Sprintf("%s := container.NewHBox(%s)\n", name, strings.Join(childVars, ", ")))
	case model.TypeGrid:
		g.usedC = true
		g.usedL = true
		g.body.WriteString(fmt.Sprintf("%s := container.New(layout.NewGridLayout(%d), %s)\n", name, n.Int("columns", 2), strings.Join(childVars, ", ")))
	case model.TypeCenter:
		g.usedC = true
		g.usedL = true
		if len(childVars) > 1 {
			cv := g.uniqueName(name + "Content")
			g.body.WriteString(fmt.Sprintf("%s := container.NewVBox(%s)\n", cv, strings.Join(childVars, ", ")))
			g.body.WriteString(fmt.Sprintf("%s := container.New(layout.NewCenterLayout(), %s)\n", name, cv))
		} else if len(childVars) == 1 {
			g.body.WriteString(fmt.Sprintf("%s := container.New(layout.NewCenterLayout(), %s)\n", name, childVars[0]))
		} else {
			g.body.WriteString(fmt.Sprintf("%s := container.New(layout.NewCenterLayout())\n", name))
		}
	case model.TypeCard:
		g.usedW = true
		content := "nil"
		if len(childVars) == 1 {
			content = childVars[0]
		} else if len(childVars) > 1 {
			g.usedC = true
			cv := g.uniqueName(name + "Content")
			g.body.WriteString(fmt.Sprintf("%s := container.NewVBox(%s)\n", cv, strings.Join(childVars, ", ")))
			content = cv
		}
		g.body.WriteString(fmt.Sprintf("%s := widget.NewCard(%s, %s, %s)\n", name, q(n.Text), q(n.String("subtitle", "")), content))
	case model.TypeGroup:
		g.usedW = true
		g.usedC = true
		parts := append([]string{"widget.NewLabel(" + q(n.Text) + ")"}, childVars...)
		g.body.WriteString(fmt.Sprintf("%s := container.NewVBox(%s)\n", name, strings.Join(parts, ", ")))
	case model.TypeTabs:
		g.usedC = true
		g.usedW = true
		var items []string
		for i, ch := range n.Children {
			items = append(items, fmt.Sprintf("container.NewTabItem(%s, %s)", q(childTitle(ch, i, "Tab")), childVars[i]))
		}
		if len(items) == 0 {
			items = append(items, fmt.Sprintf("container.NewTabItem(%s, widget.NewLabel(%s))", q("Tab 1"), q("Tab 1")))
		}
		g.body.WriteString(fmt.Sprintf("%s := container.NewAppTabs(%s)\n", name, strings.Join(items, ", ")))
		switch n.String("location", "Top") {
		case "Bottom":
			g.body.WriteString(fmt.Sprintf("%s.SetTabLocation(container.TabLocationBottom)\n", name))
		case "Leading":
			g.body.WriteString(fmt.Sprintf("%s.SetTabLocation(container.TabLocationLeading)\n", name))
		case "Trailing":
			g.body.WriteString(fmt.Sprintf("%s.SetTabLocation(container.TabLocationTrailing)\n", name))
		}
		h := g.handler(n, name, "onSelected", "func(*container.TabItem)", "Selected")
		g.body.WriteString(fmt.Sprintf("%s.OnSelected = %s\n", name, h))
	case model.TypeAccordion:
		g.usedW = true
		var items []string
		for i, ch := range n.Children {
			items = append(items, fmt.Sprintf("widget.NewAccordionItem(%s, %s)", q(childTitle(ch, i, "Section")), childVars[i]))
		}
		if len(items) == 0 {
			items = append(items, fmt.Sprintf("widget.NewAccordionItem(%s, widget.NewLabel(%s))", q("Section 1"), q("Section 1")))
		}
		g.body.WriteString(fmt.Sprintf("%s := widget.NewAccordion(%s)\n", name, strings.Join(items, ", ")))
		if n.Bool("multiOpen", false) {
			g.body.WriteString(fmt.Sprintf("%s.MultiOpen = true\n", name))
		}
	case model.TypeForm:
		g.usedW = true
		var items []string
		for i, ch := range n.Children {
			label := ch.Name
			if label == "" {
				label = ch.Text
			}
			if label == "" {
				label = string(ch.Type)
			}
			items = append(items, fmt.Sprintf("widget.NewFormItem(%s, %s)", q(label), childVars[i]))
		}
		if len(items) == 0 {
			items = append(items, "widget.NewFormItem("+q("Name")+", widget.NewEntry())")
		}
		g.body.WriteString(fmt.Sprintf("%s := widget.NewForm(%s)\n", name, strings.Join(items, ", ")))
		hSubmit := g.handler(n, name, "onSubmit", "func()", "Submitted")
		g.body.WriteString(fmt.Sprintf("%s.OnSubmit = %s\n", name, hSubmit))
		hCancel := g.handler(n, name, "onCancel", "func()", "Cancelled")
		g.body.WriteString(fmt.Sprintf("%s.OnCancel = %s\n", name, hCancel))
	case model.TypeList:
		g.usedW = true
		opts := splitCSV(n.String("options", "Item A,Item B,Item C"))
		itemsVar := g.uniqueName(name + "Items")
		g.body.WriteString(fmt.Sprintf("%s := %s\n", itemsVar, sliceLiteral(opts)))
		g.body.WriteString(fmt.Sprintf("%s := widget.NewList(\n", name))
		g.body.WriteString(fmt.Sprintf("\tfunc() int { return len(%s) },\n", itemsVar))
		g.body.WriteString("\tfunc() fyne.CanvasObject { return widget.NewLabel(\"\") },\n")
		g.body.WriteString(fmt.Sprintf("\tfunc(i widget.ListItemID, o fyne.CanvasObject) { if int(i) < len(%s) { o.(*widget.Label).SetText(%s[i]) } },\n", itemsVar, itemsVar))
		g.body.WriteString(")\n")
		h := g.handler(n, name, "onSelected", "func(widget.ListItemID)", "Selected")
		g.body.WriteString(fmt.Sprintf("%s.OnSelected = %s\n", name, h))
	case model.TypeTable:
		g.usedW = true
		g.usedStr = true
		ctor := "widget.NewTable"
		if n.Bool("headers", false) {
			ctor = "widget.NewTableWithHeaders"
		}
		g.body.WriteString(fmt.Sprintf("%s := %s(\n", name, ctor))
		g.body.WriteString(fmt.Sprintf("\tfunc() (int, int) { return %d, %d },\n", maxInt(n.Int("rows", 4), 1), maxInt(n.Int("cols", 3), 1)))
		g.body.WriteString("\tfunc() fyne.CanvasObject { return widget.NewLabel(\"\") },\n")
		g.body.WriteString("\tfunc(id widget.TableCellID, o fyne.CanvasObject) { o.(*widget.Label).SetText(\"R\" + strconv.Itoa(id.Row+1) + \" C\" + strconv.Itoa(id.Col+1)) },\n")
		g.body.WriteString(")\n")
		h := g.handler(n, name, "onSelected", "func(widget.TableCellID)", "Selected")
		g.body.WriteString(fmt.Sprintf("%s.OnSelected = %s\n", name, h))
	case model.TypeTree:
		g.usedW = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewTreeWithStrings(%s)\n", name, treeDataLiteral(treeData(n))))
		h := g.handler(n, name, "onSelected", "func(widget.TreeNodeID)", "Selected")
		g.body.WriteString(fmt.Sprintf("%s.OnSelected = %s\n", name, h))
	case model.TypeDialog:
		g.usedW = true
		g.usedDlg = true
		kind := n.String("kind", "Information")
		title := n.String("title", "Dialog")
		msg := n.String("message", "")
		// Placeholder keeps the node usable anywhere a CanvasObject is
		// expected; the real dialog is shown by the generated show func.
		g.body.WriteString(fmt.Sprintf("%s := widget.NewLabel(%s)\n", name, q("Dialog: "+kind)))
		showVar := g.dialogShows[n.ID]
		if showVar == "" {
			showVar = g.uniqueName("show" + upperFirst(name))
			g.dialogShows[n.ID] = showVar
			g.top.WriteString(fmt.Sprintf("var %s func()\n\n", showVar))
		}
		// Register the confirm handler first: its declaration (and deferred
		// assignment) live at makeUI level, outside the show closure.
		confirmHandler := ""
		if kind == "Confirm" {
			confirmHandler = g.handler(n, name, "onConfirm", "func(bool)", "Confirmed")
		}
		g.body.WriteString("// Call " + showVar + "() to display this dialog.\n")
		g.body.WriteString(fmt.Sprintf("%s = func() {\n", showVar))
		g.body.WriteString("\tif ws := fyne.CurrentApp().Driver().AllWindows(); len(ws) > 0 {\n")
		switch kind {
		case "Error":
			g.usedErr = true
			g.body.WriteString(fmt.Sprintf("\t\tdialog.NewError(errors.New(%s), ws[0]).Show()\n", q(msg)))
		case "Confirm":
			g.body.WriteString(fmt.Sprintf("\t\tdialog.NewConfirm(%s, %s, %s, ws[0]).Show()\n", q(title), q(msg), confirmHandler))
		default:
			g.body.WriteString(fmt.Sprintf("\t\tdialog.NewInformation(%s, %s, ws[0]).Show()\n", q(title), q(msg)))
		}
		g.body.WriteString("\t}\n}\n")
	case model.TypeMainMenuBar:
		g.usedW = true
		menus := model.ParseMenusProp(n.String("menus", ""))
		hasItems := false
		for _, m := range menus {
			if len(m.Items) > 0 {
				hasItems = true
			}
		}
		h := ""
		if hasItems {
			h = g.handler(n, name, "onSelected", "func(string)", "Selected")
		}
		var menuParts []string
		for _, m := range menus {
			var itemParts []string
			for _, it := range m.Items {
				if it == "-" {
					itemParts = append(itemParts, "fyne.NewMenuItemSeparator()")
				} else {
					itemParts = append(itemParts, fmt.Sprintf("fyne.NewMenuItem(%s, func() { %s(%s) })", q(it), h, q(it)))
				}
			}
			part := "fyne.NewMenu(" + q(m.Label)
			if len(itemParts) > 0 {
				part += ", " + strings.Join(itemParts, ", ")
			}
			menuParts = append(menuParts, part+")")
		}
		menuVar := g.uniqueName(name + "MainMenu")
		g.top.WriteString(fmt.Sprintf("var %s *fyne.MainMenu\n\n", menuVar))
		g.body.WriteString(fmt.Sprintf("%s := widget.NewLabel(%s)\n", name, q("MenuBar")))
		g.body.WriteString("// Attach the menu bar to your window in main(): w.SetMainMenu(" + menuVar + ")\n")
		g.body.WriteString(fmt.Sprintf("%s = fyne.NewMainMenu(%s)\n", menuVar, strings.Join(menuParts, ", ")))
	case model.TypeMenu:
		g.usedW = true
		menuItems := model.ParseMenuItemsProp(n.String("items", ""))
		h := ""
		if len(menuItems) > 0 {
			h = g.handler(n, name, "onSelected", "func(string)", "Selected")
		}
		var itemParts []string
		for _, it := range menuItems {
			if it == "-" {
				itemParts = append(itemParts, "fyne.NewMenuItemSeparator()")
			} else {
				itemParts = append(itemParts, fmt.Sprintf("fyne.NewMenuItem(%s, func() { %s(%s) })", q(it), h, q(it)))
			}
		}
		inner := "fyne.NewMenu(" + q(n.String("label", "Menu"))
		if len(itemParts) > 0 {
			inner += ", " + strings.Join(itemParts, ", ")
		}
		inner += ")"
		g.body.WriteString(fmt.Sprintf("%s := widget.NewMenu(%s)\n", name, inner))
	default:
		g.usedW = true
		g.body.WriteString(fmt.Sprintf("%s := widget.NewLabel(%s)\n", name, q(string(n.Type))))
	}

	finalName := name
	if n.Bool("disabled", false) && canDisableNode(n) {
		g.body.WriteString(fmt.Sprintf("%s.Disable()\n", name))
	}
	if !g.rootIDs[n.ID] && n.W > 0 && n.H > 0 && n.Type != model.TypeSpacer {
		g.usedC = true
		wrapped := g.uniqueName(name + "Sized")
		g.body.WriteString(fmt.Sprintf("%s := container.NewGridWrap(fyne.NewSize(%g, %g), %s)\n", wrapped, n.W, n.H, name))
		finalName = wrapped
	}
	if n.Bool("hidden", false) {
		g.body.WriteString(fmt.Sprintf("%s.Hide()\n", finalName))
	}

	g.names[n.ID] = finalName
	return finalName
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func q(s string) string { return strconv.Quote(s) }

func sliceLiteral(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = q(s)
	}
	return "[]string{" + strings.Join(quoted, ", ") + "}"
}

func optionsLiteral(csv string) string { return sliceLiteral(splitCSV(csv)) }

func treeDataLiteral(data map[string][]string) string {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", q(k), sliceLiteral(data[k])))
	}
	return "map[string][]string{" + strings.Join(parts, ", ") + "}"
}

func splitCSV(s string) []string {
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		r = strings.TrimSpace(r)
		if r != "" {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		out = []string{"Item"}
	}
	return out
}

func themeExpr(name string) string {
	special := map[string]string{
		"Mail":             "MailSendIcon",
		"Edit":             "DocumentCreateIcon",
		"NavigatePrevious": "NavigateBackIcon",
		"MoveLeft":         "NavigateBackIcon",
		"MoveRight":        "NavigateNextIcon",
		"Clipboard":        "ContentPasteIcon",
	}
	if fn, ok := special[name]; ok {
		return "theme." + fn + "()"
	}
	clean := strings.ReplaceAll(name, " ", "")
	clean = strings.ReplaceAll(clean, "-", "")
	return "theme." + clean + "Icon()"
}

func alignExpr(s string) string {
	switch s {
	case "Center":
		return "fyne.TextAlignCenter"
	case "Trailing":
		return "fyne.TextAlignTrailing"
	default:
		return "fyne.TextAlignLeading"
	}
}

func wrapExpr(s string) string {
	switch s {
	case "Word":
		return "fyne.TextWrapWord"
	case "Break":
		return "fyne.TextWrapBreak"
	default:
		return "fyne.TextWrapOff"
	}
}

func truncExpr(s string) string {
	switch s {
	case "Off":
		return "fyne.TextTruncateOff"
	case "Clip":
		return "fyne.TextTruncateClip"
	default:
		return "fyne.TextTruncateEllipsis"
	}
}

func importanceExpr(s string) string {
	switch s {
	case "High", "Low", "Danger", "Warning", "Success":
		return "widget." + s + "Importance"
	default:
		return "widget.MediumImportance"
	}
}

func buttonAlignExpr(s string) string {
	switch s {
	case "Leading":
		return "widget.ButtonAlignLeading"
	case "Trailing":
		return "widget.ButtonAlignTrailing"
	default:
		return "widget.ButtonAlignCenter"
	}
}

func fillExpr(s string) string {
	switch s {
	case "Stretch":
		return "canvas.ImageFillStretch"
	case "Original":
		return "canvas.ImageFillOriginal"
	case "Cover":
		return "canvas.ImageFillCover"
	default:
		return "canvas.ImageFillContain"
	}
}

func styleExpr(n *model.WidgetNode) string {
	var parts []string
	if n.Bool("bold", false) {
		parts = append(parts, "Bold: true")
	}
	if n.Bool("italic", false) {
		parts = append(parts, "Italic: true")
	}
	if n.Bool("monospace", false) {
		parts = append(parts, "Monospace: true")
	}
	if len(parts) == 0 {
		return "fyne.TextStyle{}"
	}
	return "fyne.TextStyle{" + strings.Join(parts, ", ") + "}"
}

func themeColorConst(s string) (string, bool) {
	m := map[string]string{
		"primary": "ColorNamePrimary", "foreground": "ColorNameForeground", "background": "ColorNameBackground",
		"button": "ColorNameButton", "disabledbutton": "ColorNameDisabledButton", "disabled": "ColorNameDisabled",
		"error": "ColorNameError", "focus": "ColorNameFocus", "hover": "ColorNameHover", "hyperlink": "ColorNameHyperlink",
		"inputbackground": "ColorNameInputBackground", "inputborder": "ColorNameInputBorder",
		"menubackground": "ColorNameMenuBackground", "overlaybackground": "ColorNameOverlayBackground",
		"placeholder": "ColorNamePlaceHolder", "pressed": "ColorNamePressed", "scrollbar": "ColorNameScrollBar",
		"scrollbarbackground": "ColorNameScrollBarBackground", "selection": "ColorNameSelection",
		"separator": "ColorNameSeparator", "shadow": "ColorNameShadow", "success": "ColorNameSuccess", "warning": "ColorNameWarning",
	}
	v, ok := m[strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))]
	return v, ok
}

func (g *CodeGen) colorExpr(s string) string {
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "Transparent") {
		g.usedCol = true
		return "color.Transparent"
	}
	if c, ok := model.ParseHexColor(s); ok {
		g.usedCol = true
		return fmt.Sprintf("color.NRGBA{R: %d, G: %d, B: %d, A: %d}", c.R, c.G, c.B, c.A)
	}
	if name, ok := themeColorConst(s); ok {
		g.usedTh = true
		return "theme.Color(theme." + name + ")"
	}
	g.usedCol = true
	return "color.Black"
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}
