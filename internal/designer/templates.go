package designer

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/example/fynedesigner/internal/model"
)

func (d *Designer) loadTemplate(title string, w, h float32, nodes []*model.WidgetNode) {
	d.pushHistory("Load template")
	d.applyProject(projectFile{Title: title, Width: float64(w), Height: float64(h), Nodes: nodes})
	d.fileName = ""
}

func (d *Designer) showTemplates() {
	var dlg dialog.Dialog
	mkBtn := func(label string, icon fyne.Resource, fn func()) *widget.Button {
		return widget.NewButtonWithIcon(label, icon, func() {
			fn()
			if dlg != nil {
				dlg.Hide()
			}
		})
	}
	content := container.NewVBox(
		boldLabel("Start from a template"),
		widget.NewLabel("Templates replace the current design (use Undo to go back)."),
		widget.NewSeparator(),
		mkBtn("Sample UI", theme.GridIcon(), func() { d.loadDemo() }),
		mkBtn("Login Form", theme.AccountIcon(), func() { d.loadTemplate("Login", 480, 620, loginNodes()) }),
		mkBtn("Settings with Tabs", theme.SettingsIcon(), func() { d.loadTemplate("Settings", 760, 560, settingsNodes()) }),
		mkBtn("Dashboard", theme.HomeIcon(), func() { d.loadTemplate("Dashboard", 980, 680, dashboardNodes()) }),
		mkBtn("Master / Detail (CRUD)", theme.ListIcon(), func() { d.loadTemplate("People", 900, 620, crudNodes()) }),
		mkBtn("Blank Canvas", theme.ContentAddIcon(), func() { d.newProject() }),
	)
	dlg = dialog.NewCustom("Templates", "Close", content, d.win)
	dlg.Resize(fyne.NewSize(460, 380))
	dlg.Show()
}

func labelledEntry(label, placeholder string, password bool) *model.WidgetNode {
	box := mkNode(model.TypeVBox, "")
	l := mkNode(model.TypeLabel, label)
	var e *model.WidgetNode
	if password {
		e = mkNode(model.TypePassword, "")
	} else {
		e = mkNode(model.TypeEntry, "")
	}
	e.SetString("placeholder", placeholder)
	box.Children = []*model.WidgetNode{l, e}
	return box
}

func loginNodes() []*model.WidgetNode {
	card := put(mkNode(model.TypeCard, "Sign in"), 40, 40, 400, 380)
	card.SetString("subtitle", "Welcome back")
	inner := mkNode(model.TypeVBox, "")
	email := labelledEntry("Email", "you@example.com", false)
	password := labelledEntry("Password", "Your password", true)
	remember := checkNode("Remember me", true)
	login := mkNode(model.TypeButton, "Sign In")
	login.SetString("importance", "High")
	login.Name = "loginButton"
	forgot := mkNode(model.TypeHyperlink, "Forgot password?")
	forgot.SetString("url", "https://fyne.io")
	inner.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Enter your details to continue."),
		email, password, remember, login, forgot,
	}
	card.Children = []*model.WidgetNode{inner}
	return []*model.WidgetNode{card}
}

func settingsNodes() []*model.WidgetNode {
	tabs := put(mkNode(model.TypeTabs, ""), 30, 30, 680, 440)

	general := mkNode(model.TypeVBox, "")
	general.Name = "General"
	general.Children = []*model.WidgetNode{
		labelledEntry("Display name", "Ada Lovelace", false),
		labelledEntry("Email", "ada@example.com", false),
		checkNode("Receive product updates", true),
		mkNode(model.TypeButton, "Save General Settings"),
	}

	profile := mkNode(model.TypeVBox, "")
	profile.Name = "Profile"
	slider := mkNode(model.TypeSlider, "")
	slider.SetFloat("min", 0)
	slider.SetFloat("max", 100)
	slider.SetFloat("value", 65)
	slider.SetFloat("step", 5)
	role := mkNode(model.TypeSelect, "")
	role.SetString("options", "Designer,Engineer,Manager")
	role.SetString("selected", "Engineer")
	role.SetString("placeholder", "Choose a role")
	bio := mkNode(model.TypeMultiline, "")
	bio.SetString("placeholder", "Tell us about yourself…")
	profile.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Role"),
		role,
		mkNode(model.TypeLabel, "Experience level"),
		slider,
		mkNode(model.TypeLabel, "Bio"),
		bio,
		mkNode(model.TypeButton, "Save Profile"),
	}

	tabs.Children = []*model.WidgetNode{general, profile}
	return []*model.WidgetNode{tabs}
}

func statCard(title, value, delta string) *model.WidgetNode {
	card := mkNode(model.TypeCard, title)
	inner := mkNode(model.TypeVBox, "")
	inner.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, value),
		mkNode(model.TypeLabel, delta),
	}
	card.Children = []*model.WidgetNode{inner}
	return card
}

func dashboardNodes() []*model.WidgetNode {
	root := put(mkNode(model.TypeVBox, ""), 30, 30, 880, 560)

	header := mkNode(model.TypeHBox, "")
	title := mkNode(model.TypeLabel, "Overview")
	title.SetBool("bold", true)
	refresh := mkNode(model.TypeButton, "Refresh")
	refresh.SetString("icon", "ViewRefresh")
	header.Children = []*model.WidgetNode{iconNode("Home"), title, refresh}

	stats := mkNode(model.TypeGrid, "")
	stats.SetInt("columns", 3)
	stats.Children = []*model.WidgetNode{
		statCard("Revenue", "$12,450", "▲ 8% this week"),
		statCard("Active users", "3,204", "▲ 12% this week"),
		statCard("Open tickets", "17", "▼ 3 since yesterday"),
	}

	table := mkNode(model.TypeTable, "")
	table.SetInt("rows", 6)
	table.SetInt("cols", 4)
	table.SetBool("headers", true)

	progress := mkNode(model.TypeHBox, "")
	bar := mkNode(model.TypeProgress, "")
	bar.SetFloat("value", 0.72)
	progress.Children = []*model.WidgetNode{mkNode(model.TypeLabel, "Quarterly goal"), bar}

	root.Children = []*model.WidgetNode{header, stats, table, progress}
	return []*model.WidgetNode{root}
}

func crudNodes() []*model.WidgetNode {
	root := put(mkNode(model.TypeHBox, ""), 30, 30, 820, 520)

	listCard := mkNode(model.TypeCard, "People")
	list := mkNode(model.TypeList, "")
	list.SetString("options", "Ada Lovelace,Grace Hopper,Alan Turing,Margaret Hamilton")
	addBtn := mkNode(model.TypeButton, "Add Person")
	addBtn.SetString("icon", "ContentAdd")
	listBox := mkNode(model.TypeVBox, "")
	listBox.Children = []*model.WidgetNode{list, addBtn}
	listCard.Children = []*model.WidgetNode{listBox}

	form := mkNode(model.TypeForm, "")
	nameItem := mkNode(model.TypeEntry, "")
	nameItem.SetString("placeholder", "Full name")
	nameItem.Name = "nameEntry"
	emailItem := mkNode(model.TypeEntry, "")
	emailItem.SetString("placeholder", "Email address")
	activeItem := checkNode("Active", true)
	adminItem := checkNode("Administrator", false)
	form.Children = []*model.WidgetNode{nameItem, emailItem, activeItem, adminItem}

	actions := mkNode(model.TypeHBox, "")
	save := mkNode(model.TypeButton, "Save")
	save.SetString("importance", "High")
	save.Name = "saveButton"
	remove := mkNode(model.TypeButton, "Delete")
	remove.SetString("importance", "Danger")
	remove.SetString("icon", "Delete")
	actions.Children = []*model.WidgetNode{save, remove}

	detail := mkNode(model.TypeVBox, "")
	detail.Children = []*model.WidgetNode{
		mkNode(model.TypeLabel, "Person details"),
		form,
		actions,
	}
	root.Children = []*model.WidgetNode{listCard, detail}
	return []*model.WidgetNode{root}
}
