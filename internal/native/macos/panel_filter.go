//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// showFilterMenu opens the toolbar filter menu: every category, the custom
// groups and group editing, in one native menu. The capsule bar keeps only
// "all" and "favorites", so this menu is where the remaining categories and
// every group stay reachable.
func (p *Panel) showFilterMenu(anchor objc.ID) {
	menu := p.buildFilterMenu()
	defer menu.Send(sel("release"))
	menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0),
		CGPoint{X: 0, Y: bounds(anchor).Size.Height}, anchor)
}

// buildFilterMenu fills the filter menu from the current filter and groups.
// It is split from the popup so the item list can be verified without a
// running menu.
func (p *Panel) buildFilterMenu() objc.ID {
	menu := objc.ID(class("NSMenu")).Send(sel("new"))
	menu.Send(sel("setAutoenablesItems:"), false)
	for index, filter := range panelFilters {
		item := addMenuAction(menu, p, i18n.T(filter.label), filter.icon, "filterMenuPressed:", index, true)
		if p.groupID == "" && filter.value == p.filterValue {
			item.Send(sel("setState:"), int64(1))
		}
	}
	menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
	allGroups := addMenuAction(menu, p, i18n.T(i18n.PanelAllGroups), clipboardIconFolderOpen,
		"filterMenuPressed:", filterGroupTag, true)
	if p.groupID == "" {
		allGroups.Send(sel("setState:"), int64(1))
	}
	for index, group := range p.groups {
		item := addMenuAction(menu, p, group.Name, clipboardIconFolder,
			"filterMenuPressed:", filterGroupTag+1+index, true)
		if group.ID == p.groupID {
			item.Send(sel("setState:"), int64(1))
		}
	}
	menu.Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
	addMenuAction(menu, p, i18n.T(i18n.PanelNewGroup), clipboardIconPlus, "menuNewGroup:", 0, true)
	addMenuAction(menu, p, i18n.T(i18n.PanelRenameGroup), clipboardIconPencil, "menuRenameGroup:", 0, p.groupID != "")
	addMenuAction(menu, p, i18n.T(i18n.PanelDeleteGroup), clipboardIconTrash, "menuDeleteGroup:", 0, p.groupID != "")
	return menu
}

const filterGroupTag = 100

// panelFilterInNav reports whether the capsule bar has a capsule for a
// category, which is what makes the active category visible without help.
func panelFilterInNav(value string) bool {
	for _, filter := range panelFilters {
		if filter.value == value {
			return filter.capsule
		}
	}
	return false
}

// updateFilterIndicator accents the toolbar filter button while a category
// without a capsule is active. Without it the bar would show no selection and
// the filter would look inactive after picking "text", "images" or "files".
func (p *Panel) updateFilterIndicator() {
	// The idle tint mirrors newToolbarButton, so clearing the accent
	// restores the same secondary color the other toolbar icons use.
	tint := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if !panelFilterInNav(p.filterValue) {
		tint = objc.ID(classNSColor).Send(sel("controlAccentColor"))
	}
	p.filterButton.Send(sel("setContentTintColor:"), tint)
}

// applyFilterMenuItem resolves the tag of a filter menu item into a filter
// or group selection.
func (p *Panel) applyFilterMenuItem(tag int) {
	switch {
	case tag >= 0 && tag < len(panelFilters):
		p.cx.Emit("filter", panelFilters[tag].value)
	case tag == filterGroupTag:
		p.cx.Emit("group", "")
	case tag > filterGroupTag && tag-filterGroupTag-1 < len(p.groups):
		p.cx.Emit("group", p.groups[tag-filterGroupTag-1].ID)
	}
}

// addMenuAction appends one icon menu item. The menu owns the returned item,
// so callers may still adjust it (for example its state) until the menu goes
// away.
func addMenuAction(menu objc.ID, p *Panel, title string, icon clipboardIcon, action string, tag int, enabled bool) objc.ID {
	item := objc.ID(class("NSMenuItem")).Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(title), sel(action), nsString(""))
	item.Send(sel("setTarget:"), searchTarget)
	item.Send(sel("setRepresentedObject:"), p.table)
	item.Send(sel("setTag:"), int64(tag))
	item.Send(sel("setEnabled:"), enabled)
	if image := clipboardIconImage(icon, panelMenuIconSize); image != 0 {
		item.Send(sel("setImage:"), image)
	}
	menu.Send(sel("addItem:"), item)
	item.Send(sel("release"))
	return item
}
