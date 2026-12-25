// Package model defines the serializable widget tree used by the Fyne Designer
// and helpers to read/write widget properties.
package model

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// WidgetType identifies a kind of widget in the designer.
type WidgetType string

const (
	TypeWindow      WidgetType = "Window"
	TypeVBox        WidgetType = "VBox"
	TypeHBox        WidgetType = "HBox"
	TypeGrid        WidgetType = "Grid"
	TypeCenter      WidgetType = "Center"
	TypeLabel       WidgetType = "Label"
	TypeButton      WidgetType = "Button"
	TypeEntry       WidgetType = "Entry"
	TypeCheck       WidgetType = "Check"
	TypeRadio       WidgetType = "Radio"
	TypeSelect      WidgetType = "Select"
	TypeSlider      WidgetType = "Slider"
	TypeProgress    WidgetType = "ProgressBar"
	TypeCard        WidgetType = "Card"
	TypeGroup       WidgetType = "Group"
	TypeIcon        WidgetType = "Icon"
	TypeImage       WidgetType = "Image"
	TypeSeparator   WidgetType = "Separator"
	TypeList        WidgetType = "List"
	TypeTabs        WidgetType = "AppTabs"
	TypeAccordion   WidgetType = "Accordion"
	TypeForm        WidgetType = "Form"
	TypeTable       WidgetType = "Table"
	TypeTree        WidgetType = "Tree"
	TypeHyperlink   WidgetType = "Hyperlink"
	TypePassword    WidgetType = "PasswordEntry"
	TypeMultiline   WidgetType = "MultiLineEntry"
	TypeDateEntry   WidgetType = "DateEntry"
	TypeSpacer      WidgetType = "Spacer"
	TypeRectangle   WidgetType = "Rectangle"
	TypeCircle      WidgetType = "Circle"
	TypeLine        WidgetType = "Line"
	TypeCanvasText  WidgetType = "CanvasText"
	TypeCustom      WidgetType = "Custom"
	TypeDialog      WidgetType = "Dialog"
	TypeMainMenuBar WidgetType = "MainMenuBar"
	TypeMenu        WidgetType = "Menu"
)

// WidgetNode is a single node in the designed UI tree.
type WidgetNode struct {
	ID       string                 `json:"id"`
	Type     WidgetType             `json:"type"`
	Name     string                 `json:"name"`
	Text     string                 `json:"text"`
	X        float32                `json:"x"`
	Y        float32                `json:"y"`
	W        float32                `json:"w"`
	H        float32                `json:"h"`
	Props    map[string]interface{} `json:"props,omitempty"`
	Children []*WidgetNode          `json:"children,omitempty"`
}

var idCounter int

// SetIDSeed ensures newly created ids do not collide with ids loaded from disk.
func SetIDSeed(n int) {
	if n > idCounter {
		idCounter = n
	}
}

// NewNode creates a node of the given type with a fresh unique id.
func NewNode(t WidgetType) *WidgetNode {
	idCounter++
	return &WidgetNode{
		ID:    fmt.Sprintf("n%d", idCounter),
		Type:  t,
		Props: map[string]interface{}{},
	}
}

// Pos returns the absolute (top-level) position of the node.
func (n *WidgetNode) Pos() fyne.Position { return fyne.NewPos(n.X, n.Y) }

// Size returns the explicit size, or zero if the widget should use its MinSize.
func (n *WidgetNode) Size() fyne.Size { return fyne.NewSize(n.W, n.H) }

// IsContainer reports whether the node lays out children.
func (n *WidgetNode) IsContainer() bool {
	switch n.Type {
	case TypeVBox, TypeHBox, TypeGrid, TypeCenter, TypeCard, TypeGroup, TypeWindow, TypeList, TypeTabs, TypeAccordion, TypeForm, TypeTree:
		return true
	}
	return false
}

// IsTopLevelContainer reports whether the node can be freely positioned.
func (n *WidgetNode) IsTopLevelContainer() bool {
	switch n.Type {
	case TypeVBox, TypeHBox, TypeGrid, TypeCenter, TypeTabs, TypeAccordion, TypeForm:
		return true
	}
	return false
}

// String returns a string property or def when unset.
func (n *WidgetNode) String(key, def string) string {
	if n.Props == nil {
		return def
	}
	if v, ok := n.Props[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return def
}

// SetString sets a string property.
func (n *WidgetNode) SetString(key, val string) {
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props[key] = val
}

// Bool returns a boolean property or def when unset.
func (n *WidgetNode) Bool(key string, def bool) bool {
	if n.Props == nil {
		return def
	}
	if v, ok := n.Props[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

// SetBool sets a boolean property.
func (n *WidgetNode) SetBool(key string, val bool) {
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props[key] = val
}

// Int returns an integer property or def when unset. JSON numbers decode as
// float64 so we accept that as well.
func (n *WidgetNode) Int(key string, def int) int {
	if n.Props == nil {
		return def
	}
	if v, ok := n.Props[key]; ok {
		switch t := v.(type) {
		case float64:
			return int(t)
		case int:
			return t
		case int64:
			return int(t)
		}
	}
	return def
}

// SetInt sets an integer property.
func (n *WidgetNode) SetInt(key string, val int) {
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props[key] = float64(val)
}

// Float returns a float property or def when unset.
func (n *WidgetNode) Float(key string, def float64) float64 {
	if n.Props == nil {
		return def
	}
	if v, ok := n.Props[key]; ok {
		if f, ok := v.(float64); ok {
			return f
		}
	}
	return def
}

// SetFloat sets a float property.
func (n *WidgetNode) SetFloat(key string, val float64) {
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props[key] = val
}

// ParseHexColor parses #RGB, #RRGGBB and #RRGGBBAA colors.
func ParseHexColor(s string) (color.NRGBA, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, false
	}
	hex := s[1:]
	parse := func(part string) (uint64, error) { return strconv.ParseUint(part, 16, 32) }
	switch len(hex) {
	case 3:
		v, err := parse(hex)
		if err != nil {
			return color.NRGBA{}, false
		}
		return color.NRGBA{R: uint8((v >> 8 & 0xF) * 17), G: uint8((v >> 4 & 0xF) * 17), B: uint8((v & 0xF) * 17), A: 255}, true
	case 6, 8:
		v, err := parse(hex)
		if err != nil {
			return color.NRGBA{}, false
		}
		a := uint64(255)
		if len(hex) == 8 {
			a = v & 0xFF
			v >>= 8
		}
		return color.NRGBA{R: uint8(v >> 16 & 0xFF), G: uint8(v >> 8 & 0xFF), B: uint8(v & 0xFF), A: uint8(a)}, true
	}
	return color.NRGBA{}, false
}

// ThemeColorByName resolves friendly theme color names used in the inspector.
func ThemeColorByName(s string) (color.Color, bool) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "")) {
	case "primary":
		return theme.Color(theme.ColorNamePrimary), true
	case "foreground":
		return theme.Color(theme.ColorNameForeground), true
	case "background":
		return theme.Color(theme.ColorNameBackground), true
	case "button":
		return theme.Color(theme.ColorNameButton), true
	case "disabledbutton":
		return theme.Color(theme.ColorNameDisabledButton), true
	case "disabled":
		return theme.Color(theme.ColorNameDisabled), true
	case "error":
		return theme.Color(theme.ColorNameError), true
	case "focus":
		return theme.Color(theme.ColorNameFocus), true
	case "hover":
		return theme.Color(theme.ColorNameHover), true
	case "hyperlink":
		return theme.Color(theme.ColorNameHyperlink), true
	case "inputbackground":
		return theme.Color(theme.ColorNameInputBackground), true
	case "inputborder":
		return theme.Color(theme.ColorNameInputBorder), true
	case "menubackground":
		return theme.Color(theme.ColorNameMenuBackground), true
	case "overlaybackground":
		return theme.Color(theme.ColorNameOverlayBackground), true
	case "placeholder", "placeholders":
		return theme.Color(theme.ColorNamePlaceHolder), true
	case "pressed":
		return theme.Color(theme.ColorNamePressed), true
	case "scrollbar":
		return theme.Color(theme.ColorNameScrollBar), true
	case "scrollbarbackground":
		return theme.Color(theme.ColorNameScrollBarBackground), true
	case "selection":
		return theme.Color(theme.ColorNameSelection), true
	case "separator":
		return theme.Color(theme.ColorNameSeparator), true
	case "shadow":
		return theme.Color(theme.ColorNameShadow), true
	case "success":
		return theme.Color(theme.ColorNameSuccess), true
	case "warning":
		return theme.Color(theme.ColorNameWarning), true
	}
	return nil, false
}

// ParseColor parses a hex color, a friendly theme color name, or "Transparent".
func ParseColor(s string, def color.Color) color.Color {
	if strings.EqualFold(strings.TrimSpace(s), "Transparent") {
		return color.Transparent
	}
	if c, ok := ParseHexColor(s); ok {
		return c
	}
	if c, ok := ThemeColorByName(s); ok {
		return c
	}
	return def
}
