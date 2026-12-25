package designer

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

type flatEntry struct {
	node   *model.WidgetNode
	parent *model.WidgetNode
	depth  int
}

// flattenTree walks the model depth-first.
func flattenTree(nodes []*model.WidgetNode, depth int, out *[]flatEntry) {
	flattenTreeInto(nodes, nil, depth, out)
}

func flattenTreeInto(nodes []*model.WidgetNode, parent *model.WidgetNode, depth int, out *[]flatEntry) {
	for _, n := range nodes {
		*out = append(*out, flatEntry{node: n, parent: parent, depth: depth})
		flattenTreeInto(n.Children, n, depth+1, out)
	}
}

func outlinePrefix(d *Designer, n *model.WidgetNode) string {
	prefix := ""
	if n.Bool("locked", false) {
		prefix += "🔒 "
	}
	if n.Bool("hidden", false) {
		prefix += "👁‍🗨 "
	}
	if d != nil && len(d.selectedNodes) > 1 && d.isSelectedNode(n) {
		prefix += "☑ "
	}
	return prefix
}

func displayName(n *model.WidgetNode) string {
	name := string(n.Type)
	if n.Name != "" {
		name = n.Name + " (" + string(n.Type) + ")"
	}
	if n.Text != "" {
		return fmt.Sprintf("%s — %q", name, trunc(n.Text, 24))
	}
	return name
}

func trunc(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// rebuildOutline recreates the outline list from the model.
func (d *Designer) rebuildOutline() {
	d.flat = nil
	flattenTree(d.roots, 0, &d.flat)

	d.syncingOutline = true
	defer func() { d.syncingOutline = false }()

	d.outline.Refresh()
	d.syncOutlineSelectionLocked()
}

// buildOutline creates the hierarchy list widget.
// syncOutlineSelection highlights the primary selection without callbacks.
func (d *Designer) syncOutlineSelection() {
	d.syncingOutline = true
	defer func() { d.syncingOutline = false }()
	d.outline.UnselectAll()
	d.syncOutlineSelectionLocked()
}

// syncOutlineSelectionLocked assumes syncingOutline is already held.
func (d *Designer) syncOutlineSelectionLocked() {
	for i, fe := range d.flat {
		if fe.node == d.selected {
			d.outline.Select(i)
			break
		}
	}
}

func (d *Designer) buildOutline() *widget.List {
	list := widget.NewList(
		func() int { return len(d.flat) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, o fyne.CanvasObject) {
			i := int(id)
			if i < 0 || i >= len(d.flat) {
				return
			}
			fe := d.flat[i]
			lbl := o.(*widget.Label)
			lbl.SetText(strings.Repeat("    ", fe.depth) + outlinePrefix(d, fe.node) + displayName(fe.node))
		},
	)
	list.OnSelected = func(id int) {
		if d.syncingOutline {
			return
		}
		if id >= 0 && id < len(d.flat) {
			d.setSelected(d.flat[id].node)
		}
	}
	list.OnUnselected = func(_ int) {}
	return list
}
