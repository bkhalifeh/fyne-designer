package designer

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

// Event actions that can be attached to a widget event (onTapped,
// onChanged, onSelected, ...) in the inspector. "None" keeps the classic
// generated TODO handler stub. The selected action is stored per event in
// node props: "<event>.action", "<event>.target" (target node ID) and
// "<event>.text" (literal text / URL / number, may contain "{value}" for
// the event's value). Code generation and the live preview both execute
// the same actions.
var eventActions = []string{
	"None",
	"ShowDialog",
	"ShowWidget",
	"HideWidget",
	"ToggleWidget",
	"EnableWidget",
	"DisableWidget",
	"SetText",
	"SetProgress",
	"OpenURL",
	"FocusWidget",
	"CopyToClipboard",
	"RefreshWidget",
	"ShowScreen",
	"QuitApp",
}

// eventConfig is the parsed action configuration for one event of a node.
type eventConfig struct {
	Action   string
	TargetID string
	Text     string
	// Code is an optional multi-line Go snippet used as the handler body
	// instead of the preset action (exported code only; the Live Preview
	// still runs the preset action, if any).
	Code string
}

func nodeEventConfig(n *model.WidgetNode, key string) eventConfig {
	if n == nil {
		return eventConfig{Action: "None"}
	}
	action := strings.TrimSpace(n.String(key+".action", "None"))
	if action == "" {
		action = "None"
	}
	return eventConfig{
		Action:   action,
		TargetID: n.String(key+".target", ""),
		Text:     n.String(key+".text", ""),
		Code:     n.String(key+".code", ""),
	}
}

// eventKeysForType lists the event property keys a widget type supports
// (mirrors the handlers code generation wires up).
func eventKeysForType(t model.WidgetType) []string {
	switch t {
	case model.TypeButton, model.TypeHyperlink:
		return []string{"onTapped"}
	case model.TypeEntry, model.TypePassword, model.TypeMultiline, model.TypeDateEntry,
		model.TypeCheck, model.TypeRadio, model.TypeSelect:
		return []string{"onChanged"}
	case model.TypeSlider:
		return []string{"onChanged", "onChangeEnded"}
	case model.TypeList, model.TypeTable, model.TypeTabs, model.TypeTree:
		return []string{"onSelected"}
	case model.TypeForm:
		return []string{"onSubmit", "onCancel"}
	case model.TypeDialog:
		return []string{"onConfirm"}
	}
	return nil
}

// flattenNodes returns all nodes under roots in tree (preorder) order.
func flattenNodes(roots []*model.WidgetNode) []*model.WidgetNode {
	var out []*model.WidgetNode
	var walk func(n *model.WidgetNode)
	walk = func(n *model.WidgetNode) {
		if n == nil {
			return
		}
		out = append(out, n)
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// unwrapPreviewObj peels a single-child container (the GridWrap added for
// explicit sizes) off a built preview object.
func unwrapPreviewObj(obj fyne.CanvasObject) fyne.CanvasObject {
	if c, ok := obj.(*fyne.Container); ok && len(c.Objects) == 1 {
		return c.Objects[0]
	}
	return obj
}

// wirePreviewEvents attaches configured event actions to the real widgets
// built for the Live Preview window, mirroring generated-code behavior:
// dialogs are created for real and shown on demand, widgets are shown /
// hidden / enabled / disabled / retexted, URLs opened, and so on.
func (d *Designer) wirePreviewEvents(objects map[*model.WidgetNode]fyne.CanvasObject, win fyne.Window) {
	if len(objects) == 0 || win == nil {
		return
	}
	byID := make(map[string]fyne.CanvasObject, len(objects))
	for n, o := range objects {
		byID[n.ID] = o
	}

	// Real dialogs for every Dialog node, shown by ShowDialog actions
	// (and by their own Confirm callback actions).
	shows := make(map[string]func())
	for n := range objects {
		if n.Type != model.TypeDialog {
			continue
		}
		title := n.String("title", "Dialog")
		msg := n.String("message", "")
		switch n.String("kind", "Information") {
		case "Error":
			dlg := dialog.NewError(errors.New(msg), win)
			shows[n.ID] = dlg.Show
		case "Confirm":
			node := n
			dlg := dialog.NewConfirm(title, msg, func(b bool) {
				d.runPreviewAction(node, "onConfirm", byID, shows, win, b)
			}, win)
			shows[n.ID] = dlg.Show
		default:
			dlg := dialog.NewInformation(title, msg, win)
			shows[n.ID] = dlg.Show
		}
	}

	for n, obj := range objects {
		if n.Type == model.TypeDialog {
			continue // wired through its creation above
		}
		for _, key := range eventKeysForType(n.Type) {
			cfg := nodeEventConfig(n, key)
			if cfg.Action == "" || cfg.Action == "None" {
				continue
			}
			d.attachPreviewHandler(n, unwrapPreviewObj(obj), key, byID, shows, win)
		}
	}
}

func (d *Designer) attachPreviewHandler(n *model.WidgetNode, obj fyne.CanvasObject, key string, byID map[string]fyne.CanvasObject, shows map[string]func(), win fyne.Window) {
	run := func(v any) { d.runPreviewAction(n, key, byID, shows, win, v) }
	switch n.Type {
	case model.TypeButton:
		if w, ok := obj.(*widget.Button); ok {
			w.OnTapped = func() { run(nil) }
		}
	case model.TypeHyperlink:
		if w, ok := obj.(*widget.Hyperlink); ok {
			w.OnTapped = func() { run(nil) }
		}
	case model.TypeEntry, model.TypePassword, model.TypeMultiline:
		if w, ok := obj.(*widget.Entry); ok {
			w.OnChanged = func(s string) { run(s) }
		}
	case model.TypeDateEntry:
		if w, ok := obj.(*widget.DateEntry); ok {
			w.OnChanged = func(t *time.Time) { run(t) }
		}
	case model.TypeCheck:
		if w, ok := obj.(*widget.Check); ok {
			w.OnChanged = func(b bool) { run(b) }
		}
	case model.TypeRadio:
		if w, ok := obj.(*widget.RadioGroup); ok {
			w.OnChanged = func(s string) { run(s) }
		}
	case model.TypeSelect:
		if w, ok := obj.(*widget.Select); ok {
			w.OnChanged = func(s string) { run(s) }
		}
	case model.TypeSlider:
		if w, ok := obj.(*widget.Slider); ok {
			if key == "onChangeEnded" {
				w.OnChangeEnded = func(f float64) { run(f) }
			} else {
				w.OnChanged = func(f float64) { run(f) }
			}
		}
	case model.TypeList:
		if w, ok := obj.(*widget.List); ok {
			w.OnSelected = func(id widget.ListItemID) { run(int(id)) }
		}
	case model.TypeTabs:
		if w, ok := obj.(*container.AppTabs); ok {
			w.OnSelected = func(item *container.TabItem) {
				if item != nil {
					run(item.Text)
				} else {
					run(nil)
				}
			}
		}
	case model.TypeTable:
		if w, ok := obj.(*widget.Table); ok {
			w.OnSelected = func(id widget.TableCellID) { run(fmt.Sprintf("%d,%d", id.Row, id.Col)) }
		}
	case model.TypeTree:
		if w, ok := obj.(*widget.Tree); ok {
			w.OnSelected = func(id widget.TreeNodeID) { run(string(id)) }
		}
	case model.TypeForm:
		if w, ok := obj.(*widget.Form); ok {
			if key == "onCancel" {
				w.OnCancel = func() { run(nil) }
			} else {
				w.OnSubmit = func() { run(nil) }
			}
		}
	}
}

// runPreviewAction executes one configured event action against preview
// objects, mirroring the statements code generation emits.
func (d *Designer) runPreviewAction(src *model.WidgetNode, key string, byID map[string]fyne.CanvasObject, shows map[string]func(), win fyne.Window, value any) {
	cfg := nodeEventConfig(src, key)
	target := unwrapPreviewObj(byID[cfg.TargetID])

	valueStr := ""
	switch v := value.(type) {
	case nil:
		valueStr = ""
	case *time.Time:
		if v != nil {
			valueStr = v.Format("2006-01-02")
		}
	default:
		valueStr = fmt.Sprint(v)
	}

	switch cfg.Action {
	case "ShowDialog":
		if fn := shows[cfg.TargetID]; fn != nil {
			fn()
		}
	case "ShowWidget":
		if target != nil {
			target.Show()
		}
	case "HideWidget":
		if target != nil {
			target.Hide()
		}
	case "ToggleWidget":
		if target != nil {
			if target.Visible() {
				target.Hide()
			} else {
				target.Show()
			}
		}
	case "EnableWidget":
		if dis, ok := target.(fyne.Disableable); ok {
			dis.Enable()
		}
	case "DisableWidget":
		if dis, ok := target.(fyne.Disableable); ok {
			dis.Disable()
		}
	case "SetText":
		if t, ok := target.(interface{ SetText(string) }); ok {
			t.SetText(strings.ReplaceAll(cfg.Text, "{value}", valueStr))
		}
	case "SetProgress":
		v, _ := strconv.ParseFloat(strings.TrimSpace(cfg.Text), 64)
		if t, ok := target.(interface{ SetValue(float64) }); ok {
			t.SetValue(v)
		}
	case "OpenURL":
		if app := currentAppSafe(); app != nil {
			if u, err := url.Parse(cfg.Text); err == nil {
				_ = app.OpenURL(u)
			}
		}
	case "FocusWidget":
		if foc, ok := target.(fyne.Focusable); ok && win != nil {
			win.Canvas().Focus(foc)
		}
	case "CopyToClipboard":
		if app := currentAppSafe(); app != nil {
			app.Clipboard().SetContent(strings.ReplaceAll(cfg.Text, "{value}", valueStr))
		}
	case "RefreshWidget":
		if target != nil {
			target.Refresh()
		}
	case "ShowScreen":
		if target != nil && win != nil {
			win.SetContent(target)
		}
	case "QuitApp":
		// Never quit the designer itself from a preview.
		if win != nil {
			dialog.ShowInformation("Quit", "In the exported app this quits the application.", win)
		}
	}
}
