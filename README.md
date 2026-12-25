# Fyne Designer

A **drag & drop visual designer for [Fyne](https://fyne.io) (Go)** — think
*Qt Designer, but for Fyne*. Build your UI by dragging widgets onto a canvas,
edit properties in the inspector, then export ready-to-run Go code.

![toolkit](https://img.shields.io/badge/built%20with-Fyne%20v2.8.5-blue) ![go](https://img.shields.io/badge/Go-1.24+-00ADD8) [![CI](https://github.com/bkhalifeh/fyne-designer/actions/workflows/ci.yml/badge.svg)](https://github.com/bkhalifeh/fyne-designer/actions/workflows/ci.yml)

**Repository:** [github.com/bkhalifeh/fyne-designer](https://github.com/bkhalifeh/fyne-designer)

## Screenshot

![Fyne Designer](assets/screenshot.png)

## Features

- **Widget palette** (left) — Containers (VBox, HBox, Grid, Center, Card,
  Group, AppTabs, Accordion, Form), Widgets (Label, Button, Entry,
  Password/Multi-line/Date entries, Check, Radio, Select, Slider,
  ProgressBar, Icon, Image, Hyperlink, Separator, Spacer, Dialog,
  Menu Bar, Menu), Data (List, Table, Tree), Canvas primitives
  (Rectangle, Circle, Line, CanvasText),
  and a Custom-code widget. *Click to add, drag onto the canvas, or drag
  onto a container to insert inside it.*
- **Design canvas** (center) — freely positioned top-level widgets with:
  - drag to move, corner/edge handles to resize (aspect preserved for
    icons/images/circles),
  - grid + alignment snapping with guide lines,
  - rubber-band multi-selection, zoom, fit-to-view, device presets
    (Desktop/Tablet/Phone) and rulers (Canvas Settings),
  - drag any widget onto a container to reparent it; drag a nested widget
    out to the canvas to unparent it,
  - **resizable side panels** — drag the dividers beside the palette and
    inspector (double-click resets); widths are remembered between runs.
- **Direct nested editing** — click any nested widget to select it
  (double-click a container to enter its first child), with a breadcrumb
  path in the inspector.
- **Properties inspector** (right) — searchable, grouped editors:
  text/placeholder, alignment/wrap/truncation/importance, button
  icon/importance/placement, slider step/orientation, image file picker +
  fill mode, color picker with preview, icon grid picker, multi-line
  item-list editor, numeric steppers, hidden/locked/disabled state,
  variable name, X/Y/Width/Height, event handler names (`onTapped`,
  `onChanged`, …) **with event actions** (below), plus window
  title/size and custom-code injection when
  nothing is selected. Multi-selections get align/distribute/match-size
  and group-into-layout actions.
- **Hierarchy outline** — the full widget tree with lock/hidden/multi-select
  indicators; click to select any depth.
- **History & clipboard** — undo/redo (`Ctrl+Z/Y`), copy/cut/paste,
  duplicate (`Ctrl+D`), arrow-key nudging (Shift = ×10), select-all
  (`Ctrl+A`), Delete, Esc. Recent projects and an autosave/recovery copy
  are kept in app preferences; closing with unsaved changes asks first.
- **Templates** — Sample UI, Login, Settings-with-Tabs, Dashboard, and a
  master/detail CRUD screen.
- **Live preview** — open the design in its own window with real,
  interactive widgets (Preview button, light/dark app themes included).
- **Event actions** — every widget event (`onTapped`, `onChanged`,
  `onSelected`, Tree/Form events included) can carry an action instead
  of a TODO stub: show a dialog, show/hide/toggle a widget, enable/
  disable a widget, set a widget's text (with `{value}` for the event
  value), set a progress value, open a URL, focus a widget, copy text
  to the clipboard, refresh a widget, quit, or switch screens
  (top-level widgets act as screens). Pick the action, target widget
  and text in the inspector's Events section — the target picker is
  filtered per action — or write a snippet of custom Go code as the
  handler body. Actions run identically in the Live Preview and in the
  exported program; leaving the action as *None* keeps the classic
  TODO handler.
- **Export Go code** — complete runnable `package main`, a UI-only
  `ui.go`, or a complete program plus a separate `handlers.go` declaring
  every event handler variable for you to implement (action handlers are
  assigned automatically). Formatted with `go/format`, with widget
  comments, your custom code block, and duplicate-safe variable
  names. Copy it or save it as a `.go` file.
- **Save / Open projects** — versioned JSON (`.fyne.json`, format v2;
  v1 files are migrated automatically).

## Running it

Requirements: Go 1.24+ and a C compiler. On Linux you also need the usual
Fyne/OpenGL development libraries (the `fyne` docs list them per distro);
macOS and Windows work out of the box with a C compiler installed.

```sh
git clone https://github.com/bkhalifeh/fyne-designer.git && cd fyne-designer
go mod tidy
go run .
```

Or build a binary:

```sh
go build -o fyne-designer .
./fyne-designer
```

### Packaging (optional)

With the [Fyne CLI](https://developer.fyne.io/started/packaging/) you can
produce installers / app bundles:

```sh
go install fyne.io/fyne/v2/cmd/fyne@latest
fyne package -os darwin   # or windows / linux
```

## Example output

`sample-generated/main.go` is the code exported from the built-in
**Sample UI** project — a complete program you can run with `go run`.

## Project layout

```
main.go                          app entry point
internal/model/
  model.go                       serializable widget tree (WidgetNode),
                                 color parsing helpers
  registry.go                    widget catalogue: factories + property defs
internal/designer/
  designer.go                    window assembly, toolbars, shortcuts,
                                 save/open/export, palette drag & drop,
                                 demo project
  canvas.go                      design surface: zoom, rulers, guides,
                                 rubber-band selection, resize handles,
                                 live widget builder
  interactions.go                nested select wrappers, event catchers,
                                 drag-into-container, drop targeting
  selection_ops.go               tree operations: reparent, wrap, group,
                                 align, distribute, sibling/z-order moves
  history.go                     undo/redo, clipboard, recent projects,
                                 autosave/recovery
  view.go                        zoom/device presets, snapping, canvas
                                 settings dialog, live preview
  templates.go                   starter templates (login/settings/…)
  palette.go                     clickable/draggable palette items
  events.go                      event actions + Live Preview wiring
  panels.go                      resizable palette/inspector panels
                                 (draggable dividers, persisted widths)
  inspector.go                   searchable properties panel, typed
                                 editors, multi-selection actions
  hierarchy.go                   outline tree list
  codegen.go                     model -> Fyne Go source generator
  designer_test.go               headless tests (Fyne test driver)
sample-generated/main.go         example of exported code
```

## How it works

The designer keeps an in-memory tree of `WidgetNode`s. The canvas renders
that tree with real Fyne widgets (so what you see is close to what you get),
wrapped in draggable/selectable shells. The **same tree** drives the
outline, the inspector, undo history, JSON persistence, and the Go code
generator — there is a single source of truth. Focus/tab order follows
tree order (use Move Up/Down in the inspector to change it).

## Known limitations

- Group is composed of a title label + children, as Fyne v2.8 has no
  Group widget. Card/Center auto-wrap multiple children in a vertical box.
- Dialogs are exported as package-level `showXxx()` functions that find
  the current window themselves — just call one to display the dialog.
  Menu bars
  are exported as `*fyne.MainMenu` variables to attach with
  `w.SetMainMenu(...)` in `main()`.
- Zoom scales widget layout, not font rendering (Fyne has no per-object
  transform in the canvas API used here).
- The Custom widget's constructor expression is emitted verbatim — it is
  trusted code, like the custom-code block.
- Generated event handlers are named TODO stubs ready for your code.
- There is no imported-code round-trip: you export from the designer, you
  don't import existing Go UI code back into the tree.
