// Fyne Designer — a drag & drop visual designer for Fyne (Go) applications,
// in the spirit of Qt Designer.
package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/example/fynedesigner/internal/designer"
)

func main() {
	a := app.NewWithID("com.example.fynedesigner")

	win := a.NewWindow("Fyne Designer")
	win.Resize(fyne.NewSize(1440, 920))

	_ = designer.NewDesigner(win)

	win.ShowAndRun()
}
