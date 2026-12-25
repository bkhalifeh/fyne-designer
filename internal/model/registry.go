package model

import (
	"image/color"
	"net/url"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// PropertyKind describes how a property is edited in the inspector.
type PropertyKind int

const (
	KindText    PropertyKind = iota // free text entry
	KindBool                        // check box
	KindNumber                      // numeric entry
	KindSelect                      // single choice from Options
	KindOptions                     // comma separated list
	KindColor                       // color entry with picker button
	KindFile                        // file path entry with picker button
	KindIcon                        // icon entry with picker button
)

// PropertyDef describes one editable property of a widget type.
type PropertyDef struct {
	Key     string
	Label   string
	Kind    PropertyKind
	Options []string // for KindSelect
}

// WidgetSpec describes a widget type available in the palette.
type WidgetSpec struct {
	Type        WidgetType
	Label       string
	Category    string
	Icon        fyne.Resource
	IsContainer bool
	CanDisable  bool
	Create      func(n *WidgetNode) fyne.CanvasObject
	Properties  []PropertyDef
}

// PaletteOrder lists the widget types shown in the palette, top to bottom.
var PaletteOrder = []WidgetType{
	TypeVBox, TypeHBox, TypeGrid, TypeCenter, TypeCard, TypeGroup, TypeTabs, TypeAccordion, TypeForm,
	TypeLabel, TypeButton, TypeEntry, TypePassword, TypeMultiline, TypeDateEntry, TypeCheck, TypeRadio, TypeSelect,
	TypeSlider, TypeProgress, TypeIcon, TypeImage, TypeHyperlink, TypeSeparator, TypeSpacer,
	TypeDialog, TypeMainMenuBar, TypeMenu,
	TypeList, TypeTable, TypeTree,
	TypeRectangle, TypeCircle, TypeLine, TypeCanvasText,
	TypeCustom,
}

// Common theme icon names offered in the inspector for Icon widgets.
var IconNames = []string{
	"Home", "Settings", "Mail", "Document", "DocumentCreate", "DocumentSave",
	"File", "Folder", "FolderOpen", "Search", "Help", "Info", "ViewRefresh",
	"Delete", "Confirm", "Cancel", "ContentAdd", "ContentRemove", "Edit",
	"VolumeUp", "VolumeDown", "MediaPlay", "MediaPause", "MediaStop",
	"MediaSkipNext", "MediaSkipPrevious", "NavigateNext", "NavigatePrevious",
	"MoveUp", "MoveDown", "MoveLeft", "MoveRight", "Account", "Download",
	"Upload", "List", "Grid", "ViewFullScreen", "ZoomIn", "ZoomOut",
	"Visibility", "VisibilityOff", "Question", "Warning", "Clipboard",
}

// ButtonIconOptions includes "None" for buttons without an icon.
var ButtonIconOptions = append([]string{"None"}, IconNames...)

// IconFromName resolves a theme icon by its friendly name.
func IconFromName(name string) fyne.Resource {
	switch name {
	case "Home":
		return theme.HomeIcon()
	case "Settings":
		return theme.SettingsIcon()
	case "Mail":
		return theme.MailSendIcon()
	case "Document":
		return theme.DocumentIcon()
	case "DocumentCreate":
		return theme.DocumentCreateIcon()
	case "DocumentSave":
		return theme.DocumentSaveIcon()
	case "File":
		return theme.FileIcon()
	case "Folder":
		return theme.FolderIcon()
	case "FolderOpen":
		return theme.FolderOpenIcon()
	case "Search":
		return theme.SearchIcon()
	case "Help":
		return theme.HelpIcon()
	case "Info":
		return theme.InfoIcon()
	case "ViewRefresh":
		return theme.ViewRefreshIcon()
	case "Delete":
		return theme.DeleteIcon()
	case "Confirm":
		return theme.ConfirmIcon()
	case "Cancel":
		return theme.CancelIcon()
	case "ContentAdd":
		return theme.ContentAddIcon()
	case "ContentRemove":
		return theme.ContentRemoveIcon()
	case "Edit":
		return theme.DocumentCreateIcon()
	case "VolumeUp":
		return theme.VolumeUpIcon()
	case "VolumeDown":
		return theme.VolumeDownIcon()
	case "MediaPlay":
		return theme.MediaPlayIcon()
	case "MediaPause":
		return theme.MediaPauseIcon()
	case "MediaStop":
		return theme.MediaStopIcon()
	case "MediaSkipNext":
		return theme.MediaSkipNextIcon()
	case "MediaSkipPrevious":
		return theme.MediaSkipPreviousIcon()
	case "NavigateNext":
		return theme.NavigateNextIcon()
	case "NavigatePrevious":
		return theme.NavigateBackIcon()
	case "MoveUp":
		return theme.MoveUpIcon()
	case "MoveDown":
		return theme.MoveDownIcon()
	case "MoveLeft":
		return theme.NavigateBackIcon()
	case "MoveRight":
		return theme.NavigateNextIcon()
	case "Account":
		return theme.AccountIcon()
	case "Download":
		return theme.DownloadIcon()
	case "Upload":
		return theme.UploadIcon()
	case "List":
		return theme.ListIcon()
	case "Grid":
		return theme.GridIcon()
	case "ViewFullScreen":
		return theme.ViewFullScreenIcon()
	case "ZoomIn":
		return theme.ZoomInIcon()
	case "ZoomOut":
		return theme.ZoomOutIcon()
	case "Visibility":
		return theme.VisibilityIcon()
	case "VisibilityOff":
		return theme.VisibilityOffIcon()
	case "Question":
		return theme.QuestionIcon()
	case "Warning":
		return theme.WarningIcon()
	case "Clipboard":
		return theme.ContentPasteIcon()
	default:
		return theme.HomeIcon()
	}
}

// Registry maps each supported widget type to its specification.
// It is built lazily (see ensureRegistry) because constructing theme icons
// requires a running Fyne app.
var Registry = map[WidgetType]WidgetSpec{}

var registryOnce sync.Once

func ensureRegistry() {
	registryOnce.Do(func() {
		Registry[TypeVBox] = WidgetSpec{Type: TypeVBox, Label: "Vertical Box", Category: "Containers", Icon: theme.ListIcon(), IsContainer: true}
		Registry[TypeHBox] = WidgetSpec{Type: TypeHBox, Label: "Horizontal Box", Category: "Containers", Icon: theme.GridIcon(), IsContainer: true}
		Registry[TypeGrid] = WidgetSpec{Type: TypeGrid, Label: "Grid", Category: "Containers", Icon: theme.GridIcon(), IsContainer: true,
			Properties: []PropertyDef{{Key: "columns", Label: "Columns", Kind: KindNumber}}}
		Registry[TypeCenter] = WidgetSpec{Type: TypeCenter, Label: "Center", Category: "Containers", Icon: theme.ViewFullScreenIcon(), IsContainer: true}
		Registry[TypeCard] = WidgetSpec{Type: TypeCard, Label: "Card", Category: "Containers", Icon: theme.DocumentIcon(), IsContainer: true,
			Properties: []PropertyDef{{Key: "subtitle", Label: "Subtitle", Kind: KindText}}}
		Registry[TypeGroup] = WidgetSpec{Type: TypeGroup, Label: "Group", Category: "Containers", Icon: theme.FolderIcon(), IsContainer: true}
		Registry[TypeList] = WidgetSpec{Type: TypeList, Label: "List", Category: "Data", Icon: theme.ListIcon(), IsContainer: true,
			Properties: []PropertyDef{{Key: "options", Label: "Items (csv)", Kind: KindOptions}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}

		Registry[TypeLabel] = WidgetSpec{Type: TypeLabel, Label: "Label", Category: "Widgets", Icon: theme.DocumentIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				l := widget.NewLabelWithStyle(n.Text, textAlignFromString(n.String("alignment", "Leading")), styleFromNode(n))
				l.Wrapping = textWrapFromString(n.String("wrap", "None"))
				l.Truncation = truncationFromString(n.String("truncation", "Ellipsis"))
				l.Importance = importanceFromString(n.String("importance", "Medium"))
				l.Selectable = n.Bool("selectable", false)
				return l
			},
			Properties: []PropertyDef{
				{Key: "text", Label: "Text", Kind: KindText},
				{Key: "alignment", Label: "Alignment", Kind: KindSelect, Options: []string{"Leading", "Center", "Trailing"}},
				{Key: "wrap", Label: "Wrap", Kind: KindSelect, Options: []string{"None", "Word", "Break"}},
				{Key: "truncation", Label: "Truncation", Kind: KindSelect, Options: []string{"Off", "Clip", "Ellipsis"}},
				{Key: "importance", Label: "Importance", Kind: KindSelect, Options: []string{"Medium", "High", "Low", "Danger", "Warning", "Success"}},
				{Key: "bold", Label: "Bold", Kind: KindBool},
				{Key: "italic", Label: "Italic", Kind: KindBool},
				{Key: "monospace", Label: "Monospace", Kind: KindBool},
				{Key: "selectable", Label: "Selectable", Kind: KindBool},
			}}
		Registry[TypeButton] = WidgetSpec{Type: TypeButton, Label: "Button", Category: "Widgets", Icon: theme.ConfirmIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				iconName := n.String("icon", "None")
				var b *widget.Button
				if iconName != "" && iconName != "None" {
					b = widget.NewButtonWithIcon(n.Text, IconFromName(iconName), func() {})
				} else {
					b = widget.NewButton(n.Text, func() {})
				}
				b.Importance = importanceFromString(n.String("importance", "Medium"))
				b.Alignment = buttonAlignFromString(n.String("alignment", "Center"))
				b.IconPlacement = buttonIconPlacementFromString(n.String("iconPlacement", "Leading"))
				return b
			},
			Properties: []PropertyDef{
				{Key: "text", Label: "Text", Kind: KindText},
				{Key: "icon", Label: "Icon", Kind: KindIcon, Options: ButtonIconOptions},
				{Key: "importance", Label: "Importance", Kind: KindSelect, Options: []string{"Medium", "High", "Low", "Danger", "Warning", "Success"}},
				{Key: "alignment", Label: "Alignment", Kind: KindSelect, Options: []string{"Center", "Leading", "Trailing"}},
				{Key: "iconPlacement", Label: "Icon placement", Kind: KindSelect, Options: []string{"Leading", "Trailing"}},
				{Key: "onTapped", Label: "On Tapped handler", Kind: KindText},
			}}
		Registry[TypeEntry] = WidgetSpec{Type: TypeEntry, Label: "Entry", Category: "Widgets", Icon: theme.DocumentCreateIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				e := widget.NewEntry()
				e.SetText(n.Text)
				e.SetPlaceHolder(n.String("placeholder", ""))
				return e
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "placeholder", Label: "Placeholder", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeCheck] = WidgetSpec{Type: TypeCheck, Label: "Check", Category: "Widgets", Icon: theme.ConfirmIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				c := widget.NewCheck(n.Text, func(bool) {})
				c.SetChecked(n.Bool("checked", false))
				return c
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "checked", Label: "Checked", Kind: KindBool}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeRadio] = WidgetSpec{Type: TypeRadio, Label: "Radio", Category: "Widgets", Icon: theme.ViewFullScreenIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				opts := splitOptions(n.String("options", "Option A,Option B"))
				r := widget.NewRadioGroup(opts, func(string) {})
				if sel := n.String("selected", ""); sel != "" {
					r.SetSelected(sel)
				}
				return r
			},
			Properties: []PropertyDef{{Key: "options", Label: "Options (csv)", Kind: KindOptions}, {Key: "selected", Label: "Selected", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeSelect] = WidgetSpec{Type: TypeSelect, Label: "Select", Category: "Widgets", Icon: theme.ConfirmIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				opts := splitOptions(n.String("options", "Option A,Option B"))
				sel := widget.NewSelect(opts, func(string) {})
				if ph := n.String("placeholder", ""); ph != "" {
					sel.PlaceHolder = ph
				}
				if v := n.String("selected", ""); v != "" {
					sel.SetSelected(v)
				}
				return sel
			},
			Properties: []PropertyDef{{Key: "options", Label: "Options (csv)", Kind: KindOptions}, {Key: "selected", Label: "Selected", Kind: KindText}, {Key: "placeholder", Label: "Placeholder", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeSlider] = WidgetSpec{Type: TypeSlider, Label: "Slider", Category: "Widgets", Icon: theme.ViewFullScreenIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				s := widget.NewSlider(n.Float("min", 0), n.Float("max", 100))
				if step := n.Float("step", 1); step > 0 {
					s.Step = step
				}
				if n.String("orientation", "Horizontal") == "Vertical" {
					s.Orientation = widget.Vertical
				}
				s.SetValue(n.Float("value", 50))
				return s
			},
			Properties: []PropertyDef{
				{Key: "min", Label: "Min", Kind: KindNumber},
				{Key: "max", Label: "Max", Kind: KindNumber},
				{Key: "value", Label: "Value", Kind: KindNumber},
				{Key: "step", Label: "Step", Kind: KindNumber},
				{Key: "orientation", Label: "Orientation", Kind: KindSelect, Options: []string{"Horizontal", "Vertical"}},
				{Key: "onChanged", Label: "On Changed handler", Kind: KindText},
				{Key: "onChangeEnded", Label: "On Change Ended handler", Kind: KindText},
			}}
		Registry[TypeProgress] = WidgetSpec{Type: TypeProgress, Label: "Progress Bar", Category: "Widgets", Icon: theme.ViewFullScreenIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				if n.Bool("infinite", false) {
					return widget.NewProgressBarInfinite()
				}
				p := widget.NewProgressBar()
				p.SetValue(n.Float("value", 0.3))
				return p
			},
			Properties: []PropertyDef{{Key: "value", Label: "Value (0-1)", Kind: KindNumber}, {Key: "infinite", Label: "Infinite", Kind: KindBool}}}
		Registry[TypeIcon] = WidgetSpec{Type: TypeIcon, Label: "Icon", Category: "Widgets", Icon: theme.HomeIcon(),
			Create:     func(n *WidgetNode) fyne.CanvasObject { return widget.NewIcon(IconFromName(n.String("icon", "Home"))) },
			Properties: []PropertyDef{{Key: "icon", Label: "Icon", Kind: KindIcon, Options: IconNames}}}
		Registry[TypeImage] = WidgetSpec{Type: TypeImage, Label: "Image", Category: "Widgets", Icon: theme.FileImageIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				var img *canvas.Image
				if src := n.String("source", ""); src != "" {
					img = canvas.NewImageFromFile(src)
				} else {
					img = canvas.NewImageFromResource(theme.FyneLogo())
				}
				img.FillMode = imageFillModeFromString(n.String("fillMode", "Contain"))
				img.SetMinSize(fyne.NewSize(120, 120))
				return img
			},
			Properties: []PropertyDef{{Key: "source", Label: "Source file", Kind: KindFile}, {Key: "fillMode", Label: "Fill mode", Kind: KindSelect, Options: []string{"Contain", "Stretch", "Original"}}}}
		Registry[TypeSeparator] = WidgetSpec{Type: TypeSeparator, Label: "Separator", Category: "Widgets", Icon: theme.MoreHorizontalIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject { return widget.NewSeparator() }}
		Registry[TypePassword] = WidgetSpec{Type: TypePassword, Label: "Password Entry", Category: "Widgets", Icon: theme.VisibilityOffIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				e := widget.NewPasswordEntry()
				e.SetText(n.Text)
				e.SetPlaceHolder(n.String("placeholder", ""))
				return e
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "placeholder", Label: "Placeholder", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeMultiline] = WidgetSpec{Type: TypeMultiline, Label: "Multi-line Entry", Category: "Widgets", Icon: theme.DocumentCreateIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				e := widget.NewMultiLineEntry()
				e.SetText(n.Text)
				e.SetPlaceHolder(n.String("placeholder", ""))
				return e
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "placeholder", Label: "Placeholder", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeDateEntry] = WidgetSpec{Type: TypeDateEntry, Label: "Date Entry", Category: "Widgets", Icon: theme.CalendarIcon(), CanDisable: true,
			Create: func(n *WidgetNode) fyne.CanvasObject {
				e := widget.NewDateEntry()
				if n.Text != "" {
					e.SetText(n.Text)
				}
				e.SetPlaceHolder(n.String("placeholder", ""))
				return e
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "placeholder", Label: "Placeholder", Kind: KindText}, {Key: "onChanged", Label: "On Changed handler", Kind: KindText}}}
		Registry[TypeHyperlink] = WidgetSpec{Type: TypeHyperlink, Label: "Hyperlink", Category: "Widgets", Icon: theme.MailSendIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				u, err := url.Parse(n.String("url", "https://fyne.io"))
				if err != nil || u == nil {
					u, _ = url.Parse("https://fyne.io")
				}
				return widget.NewHyperlink(n.Text, u)
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "url", Label: "URL", Kind: KindText}, {Key: "onTapped", Label: "On Tapped handler", Kind: KindText}}}
		Registry[TypeSpacer] = WidgetSpec{Type: TypeSpacer, Label: "Spacer", Category: "Widgets", Icon: theme.MoreHorizontalIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject { return layout.NewSpacer() }}
		Registry[TypeTabs] = WidgetSpec{Type: TypeTabs, Label: "App Tabs", Category: "Containers", Icon: theme.GridIcon(), IsContainer: true,
			Properties: []PropertyDef{{Key: "location", Label: "Location", Kind: KindSelect, Options: []string{"Top", "Bottom", "Leading", "Trailing"}}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}
		Registry[TypeAccordion] = WidgetSpec{Type: TypeAccordion, Label: "Accordion", Category: "Containers", Icon: theme.ListIcon(), IsContainer: true,
			Properties: []PropertyDef{{Key: "multiOpen", Label: "Multi open", Kind: KindBool}}}
		Registry[TypeForm] = WidgetSpec{Type: TypeForm, Label: "Form", Category: "Containers", Icon: theme.DocumentCreateIcon(), IsContainer: true, CanDisable: true,
			Properties: []PropertyDef{{Key: "onSubmit", Label: "On Submit handler", Kind: KindText}, {Key: "onCancel", Label: "On Cancel handler", Kind: KindText}}}
		Registry[TypeMainMenuBar] = WidgetSpec{Type: TypeMainMenuBar, Label: "Menu Bar", Category: "Widgets", Icon: theme.ListIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				var objs []fyne.CanvasObject
				for _, m := range ParseMenusProp(n.String("menus", "")) {
					objs = append(objs, widget.NewButton(m.Label, nil))
				}
				if len(objs) == 0 {
					objs = append(objs, widget.NewLabel("Menu Bar"))
				}
				return container.NewHBox(objs...)
			},
			Properties: []PropertyDef{{Key: "menus", Label: "Menus (Menu: Items)", Kind: KindOptions}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}
		Registry[TypeMenu] = WidgetSpec{Type: TypeMenu, Label: "Menu", Category: "Widgets", Icon: theme.ListIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				var items []*fyne.MenuItem
				for _, label := range ParseMenuItemsProp(n.String("items", "")) {
					if label == "-" {
						items = append(items, fyne.NewMenuItemSeparator())
					} else {
						items = append(items, fyne.NewMenuItem(label, nil))
					}
				}
				return widget.NewMenu(fyne.NewMenu(n.String("label", "Menu"), items...))
			},
			Properties: []PropertyDef{{Key: "label", Label: "Label", Kind: KindText}, {Key: "items", Label: "Items (one per line, - = separator)", Kind: KindOptions}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}
		Registry[TypeDialog] = WidgetSpec{Type: TypeDialog, Label: "Dialog", Category: "Widgets", Icon: theme.InfoIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				// Visual mock of the dialog as it will appear when shown.
				buttons := []fyne.CanvasObject{widget.NewButton("OK", nil)}
				if n.String("kind", "Information") == "Confirm" {
					buttons = []fyne.CanvasObject{widget.NewButton("Cancel", nil), widget.NewButton("OK", nil)}
				}
				content := container.NewVBox(
					widget.NewLabelWithStyle(n.String("title", "Dialog"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
					widget.NewLabel(n.String("message", "")),
					container.NewHBox(buttons...),
				)
				return widget.NewCard("", "", content)
			},
			Properties: []PropertyDef{{Key: "kind", Label: "Kind", Kind: KindSelect, Options: []string{"Information", "Error", "Confirm"}}, {Key: "title", Label: "Title", Kind: KindText}, {Key: "message", Label: "Message", Kind: KindText}, {Key: "onConfirm", Label: "On Confirm handler", Kind: KindText}}}
		Registry[TypeTable] = WidgetSpec{Type: TypeTable, Label: "Table", Category: "Data", Icon: theme.GridIcon(),
			Properties: []PropertyDef{{Key: "rows", Label: "Rows", Kind: KindNumber}, {Key: "cols", Label: "Columns", Kind: KindNumber}, {Key: "headers", Label: "Show headers", Kind: KindBool}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}
		Registry[TypeTree] = WidgetSpec{Type: TypeTree, Label: "Tree", Category: "Data", Icon: theme.FolderOpenIcon(),
			Properties: []PropertyDef{{Key: "options", Label: "Root items (csv, when no child widgets)", Kind: KindOptions}, {Key: "onSelected", Label: "On Selected handler", Kind: KindText}}}
		Registry[TypeRectangle] = WidgetSpec{Type: TypeRectangle, Label: "Rectangle", Category: "Canvas", Icon: theme.GridIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				r := canvas.NewRectangle(colorFromProp(n, "fillColor", "Primary"))
				r.StrokeColor = colorFromProp(n, "strokeColor", "Transparent")
				r.StrokeWidth = float32(n.Float("strokeWidth", 0))
				r.CornerRadius = float32(n.Float("cornerRadius", 0))
				return r
			},
			Properties: []PropertyDef{{Key: "fillColor", Label: "Fill color", Kind: KindColor}, {Key: "strokeColor", Label: "Stroke color", Kind: KindColor}, {Key: "strokeWidth", Label: "Stroke width", Kind: KindNumber}, {Key: "cornerRadius", Label: "Corner radius", Kind: KindNumber}}}
		Registry[TypeCircle] = WidgetSpec{Type: TypeCircle, Label: "Circle", Category: "Canvas", Icon: theme.ViewFullScreenIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				c := canvas.NewCircle(colorFromProp(n, "fillColor", "Primary"))
				c.StrokeColor = colorFromProp(n, "strokeColor", "Transparent")
				c.StrokeWidth = float32(n.Float("strokeWidth", 0))
				return c
			},
			Properties: []PropertyDef{{Key: "fillColor", Label: "Fill color", Kind: KindColor}, {Key: "strokeColor", Label: "Stroke color", Kind: KindColor}, {Key: "strokeWidth", Label: "Stroke width", Kind: KindNumber}}}
		Registry[TypeLine] = WidgetSpec{Type: TypeLine, Label: "Line", Category: "Canvas", Icon: theme.NavigateNextIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				l := canvas.NewLine(colorFromProp(n, "strokeColor", "Foreground"))
				l.StrokeWidth = float32(n.Float("strokeWidth", 1))
				l.Position1 = fyne.NewPos(float32(n.Float("x1", 0)), float32(n.Float("y1", 0)))
				l.Position2 = fyne.NewPos(float32(n.Float("x2", 140)), float32(n.Float("y2", 90)))
				return l
			},
			Properties: []PropertyDef{{Key: "strokeColor", Label: "Stroke color", Kind: KindColor}, {Key: "strokeWidth", Label: "Stroke width", Kind: KindNumber}, {Key: "x1", Label: "X1", Kind: KindNumber}, {Key: "y1", Label: "Y1", Kind: KindNumber}, {Key: "x2", Label: "X2", Kind: KindNumber}, {Key: "y2", Label: "Y2", Kind: KindNumber}}}
		Registry[TypeCanvasText] = WidgetSpec{Type: TypeCanvasText, Label: "Canvas Text", Category: "Canvas", Icon: theme.DocumentIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				t := canvas.NewText(n.Text, colorFromProp(n, "color", "Foreground"))
				t.TextSize = float32(n.Float("textSize", 16))
				t.TextStyle = styleFromNode(n)
				t.Alignment = textAlignFromString(n.String("alignment", "Leading"))
				return t
			},
			Properties: []PropertyDef{{Key: "text", Label: "Text", Kind: KindText}, {Key: "color", Label: "Color", Kind: KindColor}, {Key: "textSize", Label: "Text size", Kind: KindNumber}, {Key: "alignment", Label: "Alignment", Kind: KindSelect, Options: []string{"Leading", "Center", "Trailing"}}, {Key: "bold", Label: "Bold", Kind: KindBool}, {Key: "italic", Label: "Italic", Kind: KindBool}, {Key: "monospace", Label: "Monospace", Kind: KindBool}}}
		Registry[TypeCustom] = WidgetSpec{Type: TypeCustom, Label: "Custom Code", Category: "Advanced", Icon: theme.DocumentCreateIcon(),
			Create: func(n *WidgetNode) fyne.CanvasObject {
				label := n.String("constructor", "")
				if label == "" {
					label = n.Text
				}
				if label == "" {
					label = "Custom widget"
				}
				return widget.NewLabel("Custom: " + label)
			},
			Properties: []PropertyDef{{Key: "constructor", Label: "Constructor expression", Kind: KindText}}}
	})
}

func splitOptions(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		out = []string{"Item"}
	}
	return out
}

// Spec returns the spec for a type, or a fallback label spec.
func Spec(t WidgetType) WidgetSpec {
	ensureRegistry()
	if s, ok := Registry[t]; ok {
		return s
	}
	return WidgetSpec{Type: t, Label: string(t)}
}

// DefaultText returns a sensible default text/label for newly created widgets.
func DefaultText(t WidgetType) string {
	switch t {
	case TypeLabel:
		return "Label"
	case TypeButton:
		return "Button"
	case TypeEntry:
		return "Entry"
	case TypeCheck:
		return "Check"
	case TypeCard:
		return "Card Title"
	case TypeGroup:
		return "Group"
	case TypeHyperlink:
		return "Fyne"
	case TypeCanvasText:
		return "Text"
	case TypeCustom:
		return "Custom widget"
	default:
		return ""
	}
}

// DefaultSize returns a default explicit size for container widgets.
func DefaultSize(t WidgetType) fyne.Size {
	switch t {
	case TypeVBox, TypeHBox, TypeGrid, TypeCenter, TypeCard, TypeGroup, TypeList, TypeCustom:
		return fyne.NewSize(220, 160)
	case TypeTabs:
		return fyne.NewSize(380, 230)
	case TypeAccordion:
		return fyne.NewSize(320, 190)
	case TypeForm, TypeTable:
		return fyne.NewSize(340, 190)
	case TypeTree:
		return fyne.NewSize(260, 190)
	case TypeDialog:
		return fyne.NewSize(340, 230)
	case TypeMainMenuBar:
		return fyne.NewSize(440, 42)
	case TypeMenu:
		return fyne.NewSize(240, 44)
	case TypeRectangle, TypeLine:
		return fyne.NewSize(150, 95)
	case TypeCircle:
		return fyne.NewSize(100, 100)
	default:
		return fyne.NewSize(0, 0)
	}
}

// MenuDef is one parsed entry of a MainMenuBar "menus" property:
// "File: New, Open, Save" becomes {Label: "File", Items: [New Open Save]}.
type MenuDef struct {
	Label string
	Items []string
}

// ParseMenusProp parses the multi-line "Menu: Item, Item" format used by
// the Menu Bar widget. A line without a colon is a menu with no items.
func ParseMenusProp(s string) []MenuDef {
	var out []MenuDef
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		label, itemsPart, hasColon := strings.Cut(line, ":")
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		def := MenuDef{Label: label}
		if hasColon {
			for _, item := range strings.Split(itemsPart, ",") {
				if item = strings.TrimSpace(item); item != "" {
					def.Items = append(def.Items, item)
				}
			}
		}
		out = append(out, def)
	}
	return out
}

// ParseMenuItemsProp parses the one-item-per-line format of the Menu
// widget. The item "-" denotes a separator.
func ParseMenuItemsProp(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func colorFromProp(n *WidgetNode, key, def string) color.Color {
	return ParseColor(n.String(key, def), theme.Color(theme.ColorNameForeground))
}

func styleFromNode(n *WidgetNode) fyne.TextStyle {
	return fyne.TextStyle{Bold: n.Bool("bold", false), Italic: n.Bool("italic", false), Monospace: n.Bool("monospace", false)}
}

func textAlignFromString(s string) fyne.TextAlign {
	switch s {
	case "Center":
		return fyne.TextAlignCenter
	case "Trailing":
		return fyne.TextAlignTrailing
	default:
		return fyne.TextAlignLeading
	}
}

func textWrapFromString(s string) fyne.TextWrap {
	switch s {
	case "Word":
		return fyne.TextWrapWord
	case "Break":
		return fyne.TextWrapBreak
	default:
		return fyne.TextWrapOff
	}
}

func truncationFromString(s string) fyne.TextTruncation {
	switch s {
	case "Off":
		return fyne.TextTruncateOff
	case "Clip":
		return fyne.TextTruncateClip
	default:
		return fyne.TextTruncateEllipsis
	}
}

func importanceFromString(s string) widget.Importance {
	switch s {
	case "High":
		return widget.HighImportance
	case "Low":
		return widget.LowImportance
	case "Danger":
		return widget.DangerImportance
	case "Warning":
		return widget.WarningImportance
	case "Success":
		return widget.SuccessImportance
	default:
		return widget.MediumImportance
	}
}

func buttonAlignFromString(s string) widget.ButtonAlign {
	switch s {
	case "Leading":
		return widget.ButtonAlignLeading
	case "Trailing":
		return widget.ButtonAlignTrailing
	default:
		return widget.ButtonAlignCenter
	}
}

func buttonIconPlacementFromString(s string) widget.ButtonIconPlacement {
	if s == "Trailing" {
		return widget.ButtonIconTrailingText
	}
	return widget.ButtonIconLeadingText
}

func imageFillModeFromString(s string) canvas.ImageFill {
	switch s {
	case "Stretch":
		return canvas.ImageFillStretch
	case "Original":
		return canvas.ImageFillOriginal
	default:
		return canvas.ImageFillContain
	}
}
