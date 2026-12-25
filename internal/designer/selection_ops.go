package designer

import (
	"math"
	"sort"

	"fyne.io/fyne/v2"

	"github.com/example/fynedesigner/internal/model"
)

// --- tree navigation -------------------------------------------------------

func indexOfNode(nodes []*model.WidgetNode, target *model.WidgetNode) int {
	for i, n := range nodes {
		if n == target {
			return i
		}
	}
	return -1
}

func (d *Designer) parentAndSiblings(target *model.WidgetNode) (parent *model.WidgetNode, siblings []*model.WidgetNode, index int) {
	if idx := indexOfNode(d.roots, target); idx >= 0 {
		return nil, d.roots, idx
	}
	var walk func(nodes []*model.WidgetNode, par *model.WidgetNode) bool
	walk = func(nodes []*model.WidgetNode, par *model.WidgetNode) bool {
		for _, n := range nodes {
			if idx := indexOfNode(n.Children, target); idx >= 0 {
				parent, siblings, index = n, n.Children, idx
				return true
			}
			if walk(n.Children, n) {
				return true
			}
		}
		return false
	}
	walk(d.roots, nil)
	return parent, siblings, index
}

func (d *Designer) parentOf(target *model.WidgetNode) *model.WidgetNode {
	parent, _, _ := d.parentAndSiblings(target)
	return parent
}

func (d *Designer) ancestorsOf(target *model.WidgetNode) []*model.WidgetNode {
	var chain []*model.WidgetNode
	for p := d.parentOf(target); p != nil; p = d.parentOf(p) {
		chain = append([]*model.WidgetNode{p}, chain...)
	}
	return chain
}

// isAncestor reports whether a is a strict ancestor of n.
func isAncestor(a, n *model.WidgetNode) bool {
	if a == nil || n == nil {
		return false
	}
	for _, c := range a.Children {
		if c == n || isAncestor(a, c) && false {
			return true
		}
		if containsNode(c, n) {
			return true
		}
	}
	return false
}

func containsNode(root, target *model.WidgetNode) bool {
	if root == nil || target == nil {
		return false
	}
	if root == target {
		return true
	}
	for _, c := range root.Children {
		if containsNode(c, target) {
			return true
		}
	}
	return false
}

func (d *Designer) detachNode(target *model.WidgetNode) bool {
	parent, siblings, idx := d.parentAndSiblings(target)
	if idx < 0 {
		return false
	}
	rest := make([]*model.WidgetNode, 0, len(siblings)-1)
	rest = append(rest, siblings[:idx]...)
	rest = append(rest, siblings[idx+1:]...)
	if parent == nil {
		d.roots = rest
	} else {
		parent.Children = rest
	}
	return true
}

func (d *Designer) insertNodeAt(parent *model.WidgetNode, index int, node *model.WidgetNode) {
	if parent == nil {
		if index < 0 || index > len(d.roots) {
			index = len(d.roots)
		}
		d.roots = append(d.roots, nil)
		copy(d.roots[index+1:], d.roots[index:])
		d.roots[index] = node
		return
	}
	if index < 0 || index > len(parent.Children) {
		index = len(parent.Children)
	}
	parent.Children = append(parent.Children, nil)
	copy(parent.Children[index+1:], parent.Children[index:])
	parent.Children[index] = node
}

// reparentNode moves node under target (nil = canvas root) at index.
// It refuses moves into the node's own subtree and into locked/full containers.
func (d *Designer) reparentNode(node, target *model.WidgetNode, index int, alreadyPushed bool) bool {
	if node == nil || node == target || isAncestor(node, target) {
		return false
	}
	if target != nil && !d.canAcceptChildren(target, node) {
		return false
	}
	if node.Bool("locked", false) {
		return false
	}
	if !alreadyPushed {
		d.pushHistory("Move widget")
	}
	if !d.detachNode(node) {
		return false
	}
	d.insertNodeAt(target, index, node)
	return true
}

func canDisableNode(n *model.WidgetNode) bool {
	if n == nil {
		return false
	}
	switch n.Type {
	case model.TypeButton, model.TypeEntry, model.TypePassword, model.TypeMultiline, model.TypeDateEntry,
		model.TypeCheck, model.TypeRadio, model.TypeSelect, model.TypeSlider, model.TypeForm:
		return true
	}
	return model.Spec(n.Type).CanDisable
}

// --- selection helpers -----------------------------------------------------

func (d *Designer) selectAllRoots() {
	if len(d.roots) == 0 {
		d.setSelected(nil)
		return
	}
	d.setSelectedNodes(d.roots, d.roots[0])
}

func (d *Designer) selectParent() {
	if d.selected == nil {
		return
	}
	if p := d.parentOf(d.selected); p != nil {
		d.setSelected(p)
	}
}

func (d *Designer) refreshAfterTreeOp(selectNode *model.WidgetNode) {
	d.canvas.rebuild()
	d.rebuildOutline()
	if selectNode != nil {
		d.setSelected(selectNode)
	} else {
		d.rebuildInspector()
		d.updateStatus()
		d.updateHistoryButtons()
	}
}

// --- sibling ordering / z-order -------------------------------------------

func (d *Designer) swapSelectedWithSibling(delta int) {
	n := d.selected
	if n == nil || n.Bool("locked", false) {
		return
	}
	parent, siblings, idx := d.parentAndSiblings(n)
	if idx < 0 {
		return
	}
	j := idx + delta
	if j < 0 || j >= len(siblings) {
		return
	}
	d.pushHistory("Reorder widget")
	siblings[idx], siblings[j] = siblings[j], siblings[idx]
	if parent == nil {
		d.roots = siblings
	} else {
		parent.Children = siblings
	}
	d.refreshAfterTreeOp(n)
}

func (d *Designer) bringSelectedForward() {
	if d.selected == nil || !d.isRoot(d.selected) {
		return
	}
	d.swapSelectedWithSibling(1)
}

func (d *Designer) sendSelectedBackward() {
	if d.selected == nil || !d.isRoot(d.selected) {
		return
	}
	d.swapSelectedWithSibling(-1)
}

func (d *Designer) moveSelectedToCanvas() {
	n := d.selected
	if n == nil || d.isRoot(n) || n.Bool("locked", false) {
		return
	}
	d.pushHistory("Move widget to canvas")
	if !d.detachNode(n) {
		return
	}
	n.X = float32(30 + (len(d.roots)*36)%360)
	n.Y = float32(30 + (len(d.roots)*44)%320)
	d.roots = append(d.roots, n)
	d.refreshAfterTreeOp(n)
}

// --- wrapping / grouping ---------------------------------------------------

func (d *Designer) wrapSelectedIn(t model.WidgetType) {
	n := d.selected
	if n == nil || n.Bool("locked", false) {
		return
	}
	parent, siblings, idx := d.parentAndSiblings(n)
	if idx < 0 {
		return
	}
	d.pushHistory("Wrap widget")
	containerNode := model.NewNode(t)
	containerNode.Text = model.DefaultText(t)
	applyTypeDefaults(containerNode)
	if parent == nil {
		containerNode.X, containerNode.Y = n.X, n.Y
		containerNode.W, containerNode.H = n.W, n.H
	}
	siblings[idx] = containerNode
	containerNode.Children = []*model.WidgetNode{n}
	if parent == nil {
		d.roots = siblings
	} else {
		parent.Children = siblings
	}
	d.refreshAfterTreeOp(containerNode)
}

func (d *Designer) groupSelectedInto(t model.WidgetType) {
	targets := d.selectionNodes()
	if len(targets) < 2 {
		return
	}
	if t == model.TypeCard || t == model.TypeCenter {
		if d.status != nil {
			d.status.SetText("Card/Center grouping needs a single widget; use VBox, HBox, or Grid instead.")
		}
		return
	}
	primary := targets[0]
	parent, siblings, _ := d.parentAndSiblings(primary)
	if siblings == nil {
		return
	}
	selectedSet := map[*model.WidgetNode]bool{}
	for _, n := range targets {
		selectedSet[n] = true
	}
	// Only group selections that share the primary's parent (sibling order preserved).
	var children []*model.WidgetNode
	firstIndex := -1
	remaining := make([]*model.WidgetNode, 0, len(siblings))
	for i, sib := range siblings {
		if selectedSet[sib] {
			if firstIndex < 0 {
				firstIndex = i
			}
			children = append(children, sib)
		} else {
			remaining = append(remaining, sib)
		}
	}
	if len(children) < 2 {
		return
	}
	d.pushHistory("Group widgets")
	containerNode := model.NewNode(t)
	containerNode.Text = model.DefaultText(t)
	applyTypeDefaults(containerNode)
	if t == model.TypeGrid {
		cols := int(math.Ceil(math.Sqrt(float64(len(children)))))
		if cols < 1 {
			cols = 1
		}
		containerNode.SetInt("columns", cols)
	}
	containerNode.Children = children
	if parent == nil {
		// Position/size from the children's bounding box.
		minX, minY := children[0].X, children[0].Y
		maxX, maxY := minX, minY
		for _, c := range children {
			s := d.effectiveRootSize(c)
			if c.X < minX {
				minX = c.X
			}
			if c.Y < minY {
				minY = c.Y
			}
			if c.X+s.Width > maxX {
				maxX = c.X + s.Width
			}
			if c.Y+s.Height > maxY {
				maxY = c.Y + s.Height
			}
		}
		containerNode.X, containerNode.Y = minX, minY
		containerNode.W, containerNode.H = maxX-minX, maxY-minY
	}
	insertAt := firstIndex
	// firstIndex counts removed siblings before it too; recompute against remaining.
	insertAt = 0
	for i, sib := range siblings {
		if sib == children[0] {
			break
		}
		if !selectedSet[sib] {
			insertAt++
		} else {
			_ = i
		}
	}
	out := make([]*model.WidgetNode, 0, len(remaining)+1)
	out = append(out, remaining[:insertAt]...)
	out = append(out, containerNode)
	out = append(out, remaining[insertAt:]...)
	if parent == nil {
		d.roots = out
	} else {
		parent.Children = out
	}
	d.refreshAfterTreeOp(containerNode)
}

// --- alignment / distribution ----------------------------------------------

func (d *Designer) moveRootWrappers() {
	for _, n := range d.selectedRootNodes() {
		if e := d.canvas.entryFor(n); e != nil {
			e.wrap.Move(d.modelToView(fyne.NewPos(n.X, n.Y)))
			s := d.effectiveRootSize(n)
			e.wrap.Resize(d.modelToViewSize(s))
		}
	}
}

func (d *Designer) alignSelected(mode string) {
	nodes := d.selectedRootNodes()
	if len(nodes) < 2 {
		return
	}
	d.pushHistory("Align widgets")
	minX, minY := nodes[0].X, nodes[0].Y
	maxX, maxY := nodes[0].X, nodes[0].Y
	sizes := map[*model.WidgetNode]fyne.Size{}
	for _, n := range nodes {
		s := d.effectiveRootSize(n)
		sizes[n] = s
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+s.Width > maxX {
			maxX = n.X + s.Width
		}
		if n.Y+s.Height > maxY {
			maxY = n.Y + s.Height
		}
	}
	for _, n := range nodes {
		if n.Bool("locked", false) {
			continue
		}
		s := sizes[n]
		switch mode {
		case "left":
			n.X = minX
		case "center":
			n.X = (minX+maxX)/2 - s.Width/2
		case "right":
			n.X = maxX - s.Width
		case "top":
			n.Y = minY
		case "middle":
			n.Y = (minY+maxY)/2 - s.Height/2
		case "bottom":
			n.Y = maxY - s.Height
		}
	}
	d.moveRootWrappers()
	d.rebuildInspector()
	d.updateStatus()
}

func (d *Designer) distributeSelected(horizontal bool) {
	nodes := d.selectedRootNodes()
	if len(nodes) < 3 {
		return
	}
	d.pushHistory("Distribute widgets")
	sorted := make([]*model.WidgetNode, len(nodes))
	copy(sorted, nodes)
	center := func(n *model.WidgetNode) float32 {
		s := d.effectiveRootSize(n)
		if horizontal {
			return n.X + s.Width/2
		}
		return n.Y + s.Height/2
	}
	sort.SliceStable(sorted, func(i, j int) bool { return center(sorted[i]) < center(sorted[j]) })
	first, last := center(sorted[0]), center(sorted[len(sorted)-1])
	step := (last - first) / float32(len(sorted)-1)
	for i, n := range sorted {
		if n.Bool("locked", false) {
			continue
		}
		s := d.effectiveRootSize(n)
		c := first + step*float32(i)
		if horizontal {
			n.X = c - s.Width/2
		} else {
			n.Y = c - s.Height/2
		}
	}
	d.moveRootWrappers()
	d.rebuildInspector()
	d.updateStatus()
}

func (d *Designer) matchSelectedSize() {
	nodes := d.selectedRootNodes()
	if len(nodes) < 2 || d.selected == nil {
		return
	}
	target := d.effectiveRootSize(d.selected)
	d.pushHistory("Match sizes")
	for _, n := range nodes {
		if n.Bool("locked", false) {
			continue
		}
		n.W, n.H = target.Width, target.Height
	}
	d.canvas.rebuild()
	d.rebuildInspector()
	d.updateStatus()
}
