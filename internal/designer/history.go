package designer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

type historyEntry struct {
	label string
	at    time.Time
	data  []byte
}

const (
	maxHistoryEntries     = 120
	historyCoalesceWindow = 900 * time.Millisecond
	recentPrefKey         = "recentProjects"
	recoveryPrefKey       = "recoveryProject"
)

func currentAppSafe() (app fyne.App) {
	defer func() {
		if recover() != nil {
			app = nil
		}
	}()
	return fyne.CurrentApp()
}

func appPrefs() (prefs fyne.Preferences) {
	defer func() {
		if recover() != nil {
			prefs = nil
		}
	}()
	a := currentAppSafe()
	if a == nil {
		return nil
	}
	return a.Preferences()
}

// pushHistory snapshots the project BEFORE a mutation. Calls with the same
// label inside the coalesce window are merged, which makes typing in the
// inspector or dragging produce one undo step instead of dozens.
func (d *Designer) pushHistory(label string) {
	if d.applyingHistory || d.suppressHistory {
		return
	}
	now := time.Now()
	if label != "" && label == d.lastHistoryLabel && now.Sub(d.lastHistoryTime) <= historyCoalesceWindow {
		d.lastHistoryTime = now
		return
	}
	data := d.projectJSONBytes()
	if len(data) == 0 {
		return
	}
	if n := len(d.undoStack); n > 0 && bytes.Equal(d.undoStack[n-1].data, data) {
		d.lastHistoryLabel = label
		d.lastHistoryTime = now
		return
	}
	d.undoStack = append(d.undoStack, historyEntry{label: label, at: now, data: data})
	if len(d.undoStack) > maxHistoryEntries {
		d.undoStack = d.undoStack[len(d.undoStack)-maxHistoryEntries:]
	}
	d.redoStack = nil
	d.lastHistoryLabel = label
	d.lastHistoryTime = now
	d.updateHistoryButtons()
}

func (d *Designer) resetHistoryCoalesce() {
	d.lastHistoryLabel = ""
	d.lastHistoryTime = time.Time{}
}

func (d *Designer) restoreSnapshot(data []byte) bool {
	var p projectFile
	if err := json.Unmarshal(data, &p); err != nil {
		return false
	}
	d.applyingHistory = true
	d.applyProject(p)
	d.applyingHistory = false
	return true
}

func (d *Designer) undo() {
	if len(d.undoStack) == 0 {
		return
	}
	entry := d.undoStack[len(d.undoStack)-1]
	d.undoStack = d.undoStack[:len(d.undoStack)-1]
	d.redoStack = append(d.redoStack, historyEntry{label: entry.label, at: time.Now(), data: d.projectJSONBytes()})
	d.restoreSnapshot(entry.data)
	d.resetHistoryCoalesce()
	d.updateHistoryButtons()
	if d.status != nil {
		d.status.SetText("Undid: " + entry.label)
	}
}

func (d *Designer) redo() {
	if len(d.redoStack) == 0 {
		return
	}
	entry := d.redoStack[len(d.redoStack)-1]
	d.redoStack = d.redoStack[:len(d.redoStack)-1]
	d.undoStack = append(d.undoStack, historyEntry{label: entry.label, at: time.Now(), data: d.projectJSONBytes()})
	d.restoreSnapshot(entry.data)
	d.resetHistoryCoalesce()
	d.updateHistoryButtons()
	if d.status != nil {
		d.status.SetText("Redid: " + entry.label)
	}
}

func (d *Designer) updateHistoryButtons() {
	setDisabled := func(b *widget.Button, disabled bool) {
		if b == nil {
			return
		}
		if disabled {
			b.Disable()
		} else {
			b.Enable()
		}
	}
	setDisabled(d.undoBtn, len(d.undoStack) == 0)
	setDisabled(d.redoBtn, len(d.redoStack) == 0)
	hasSel := len(d.selectionNodes()) > 0
	setDisabled(d.copyBtn, !hasSel)
	setDisabled(d.cutBtn, !hasSel)
	setDisabled(d.pasteBtn, len(d.clipboard) == 0)
}

// --- clipboard -------------------------------------------------------------

func findNodeByID(nodes []*model.WidgetNode, id string) *model.WidgetNode {
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
		if found := findNodeByID(n.Children, id); found != nil {
			return found
		}
	}
	return nil
}

func (d *Designer) copySelected() {
	nodes := d.selectionNodes()
	if len(nodes) == 0 {
		return
	}
	data, err := json.Marshal(nodes)
	if err != nil {
		return
	}
	d.clipboard = data
	d.clipboardSourceIDs = d.clipboardSourceIDs[:0]
	for _, n := range nodes {
		d.clipboardSourceIDs = append(d.clipboardSourceIDs, n.ID)
	}
	d.updateHistoryButtons()
	if d.status != nil {
		d.status.SetText(fmt.Sprintf("Copied %d widget(s).", len(nodes)))
	}
}

func (d *Designer) cutSelected() {
	if len(d.selectionNodes()) == 0 {
		return
	}
	d.copySelected()
	d.deleteSelected()
}

func (d *Designer) pasteClipboard() {
	if len(d.clipboard) == 0 {
		return
	}
	var sources []*model.WidgetNode
	if err := json.Unmarshal(d.clipboard, &sources); err != nil {
		return
	}
	var clones []*model.WidgetNode
	for _, src := range sources {
		if c := cloneNode(src); c != nil {
			clones = append(clones, c)
		}
	}
	if len(clones) == 0 {
		return
	}
	// Locked copies are pasted unlocked (cloneNode clears the lock).
	d.pushHistory("Paste widget")

	var parent *model.WidgetNode
	if len(clones) == 1 && len(d.selectedNodes) <= 1 && d.selected != nil && d.canAcceptChildren(d.selected, nil) {
		parent = d.selected
	}
	for i, clone := range clones {
		src := sources[i]
		switch {
		case parent != nil:
			parent.Children = append(parent.Children, clone)
		case d.isRoot(src):
			clone.X, clone.Y = src.X+24, src.Y+24
			d.roots = append(d.roots, clone)
		default:
			clone.X = float32(30 + (len(d.roots)*36)%360)
			clone.Y = float32(30 + (len(d.roots)*44)%320)
			d.roots = append(d.roots, clone)
		}
	}
	d.canvas.rebuild()
	d.rebuildOutline()
	if len(clones) == 1 {
		d.setSelected(clones[0])
	} else {
		d.setSelectedNodes(clones, clones[0])
	}
}

// --- recent projects & recovery -------------------------------------------

func (d *Designer) recentProjects() []string {
	prefs := appPrefs()
	if prefs == nil {
		return nil
	}
	raw := prefs.StringWithFallback(recentPrefKey, "")
	var list []string
	_ = json.Unmarshal([]byte(raw), &list)
	return list
}

func (d *Designer) addRecent(path string) {
	if path == "" {
		return
	}
	prefs := appPrefs()
	if prefs == nil {
		return
	}
	list := []string{path}
	for _, p := range d.recentProjects() {
		if p != path {
			list = append(list, p)
		}
	}
	if len(list) > 10 {
		list = list[:10]
	}
	if data, err := json.Marshal(list); err == nil {
		prefs.SetString(recentPrefKey, string(data))
	}
}

func (d *Designer) showRecentProjects() {
	recents := d.recentProjects()
	items := []fyne.CanvasObject{boldLabel("Recent Projects")}
	if len(recents) == 0 {
		items = append(items, widget.NewLabel("No recent projects yet. Use Open… or Save…."))
	}
	var dlg dialog.Dialog
	for _, path := range recents {
		pathCopy := path
		btn := widget.NewButtonWithIcon(shortPath(path), theme.FolderOpenIcon(), func() {
			if dlg != nil {
				dlg.Hide()
			}
			if err := d.loadProjectPath(pathCopy); err != nil {
				dialog.ShowError(err, d.win)
			}
		})
		items = append(items, btn)
	}
	dlg = dialog.NewCustom("Recent Projects", "Close", container.NewVBox(items...), d.win)
	dlg.Resize(fyne.NewSize(520, 340))
	dlg.Show()
}

func shortPath(p string) string {
	parts := strings.Split(p, "/")
	if len(parts) > 3 {
		return "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	return p
}

func (d *Designer) saveRecoveryBytes(data []byte) {
	if len(data) == 0 || d.applyingHistory {
		return
	}
	prefs := appPrefs()
	if prefs == nil {
		return
	}
	prefs.SetString(recoveryPrefKey, string(data))
}

func (d *Designer) restoreRecovery() {
	prefs := appPrefs()
	if prefs == nil {
		dialog.ShowError(fmt.Errorf("application preferences are unavailable"), d.win)
		return
	}
	raw := prefs.StringWithFallback(recoveryPrefKey, "")
	if strings.TrimSpace(raw) == "" {
		dialog.ShowInformation("Recovery", "No autosaved design was found.", d.win)
		return
	}
	var p projectFile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		dialog.ShowError(fmt.Errorf("autosave is invalid: %w", err), d.win)
		return
	}
	d.pushHistory("Restore autosave")
	d.applyProject(p)
	if d.status != nil {
		d.status.SetText("Restored autosaved design.")
	}
}
