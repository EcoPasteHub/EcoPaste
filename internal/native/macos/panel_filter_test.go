//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// filterMenuItems returns the menu's items in display order.
func filterMenuItems(menu objc.ID) []objc.ID {
	array := menu.Send(sel("itemArray"))
	count := send[uint](array, sel("count"))
	items := make([]objc.ID, count)
	for index := range items {
		items[index] = send[objc.ID](array, sel("objectAtIndex:"), uint(index))
	}
	return items
}

// TestFilterMenuListsEveryCategoryWithIcon guards the toolbar filter menu:
// every category is listed with its icon, because the capsule bar now only
// keeps "all" and "favorites".
func TestFilterMenuListsEveryCategoryWithIcon(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	i18n.SetLanguage(string(i18n.LanguageZhCN))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		objc.ID(class("NSApplication")).Send(sel("sharedApplication"))

		p := &Panel{groups: []presentation.GroupOption{
			{ID: "g1", Name: "工作"},
			{ID: "g2", Name: "常用链接"},
		}}
		menu := p.buildFilterMenu()
		defer menu.Send(sel("release"))
		items := filterMenuItems(menu)

		want := []i18n.Key{
			i18n.PanelAll, i18n.PanelTextCategory, i18n.PanelImageCategory,
			i18n.PanelFilesCategory, i18n.PanelFavorites,
		}
		if len(want) > len(items) {
			t.Fatalf("menu has %d items, want at least %d", len(items), len(want))
		}
		for index, key := range want {
			item := items[index]
			if got, want := goString(item.Send(sel("title"))), i18n.T(key); got != want {
				t.Errorf("item %d title = %q, want %q", index, got, want)
			}
			if item.Send(sel("image")) == 0 {
				t.Errorf("item %d (%s) has no icon", index, i18n.T(key))
			}
			if tag := send[int64](item, sel("tag")); tag != int64(index) {
				t.Errorf("item %d tag = %d, want %d", index, tag, index)
			}
		}

		rest := items[len(want):]
		if len(rest) == 0 || !send[bool](rest[0], sel("isSeparatorItem")) {
			t.Fatal("category section is not followed by a separator")
		}
		allGroups := rest[1]
		if got, want := goString(allGroups.Send(sel("title"))), i18n.T(i18n.PanelAllGroups); got != want {
			t.Errorf("all groups title = %q, want %q", got, want)
		}
		if allGroups.Send(sel("image")) == 0 {
			t.Error("all groups item has no icon")
		}
		if tag := send[int64](allGroups, sel("tag")); tag != filterGroupTag {
			t.Errorf("all groups tag = %d, want %d", tag, filterGroupTag)
		}
		for index, group := range p.groups {
			item := rest[2+index]
			if got := goString(item.Send(sel("title"))); got != group.Name {
				t.Errorf("group item %d title = %q, want %q", index, got, group.Name)
			}
			if item.Send(sel("image")) == 0 {
				t.Errorf("group item %d has no icon", index)
			}
			if tag := send[int64](item, sel("tag")); tag != int64(filterGroupTag+1+index) {
				t.Errorf("group item %d tag = %d, want %d", index, tag, filterGroupTag+1+index)
			}
		}

		actions := rest[2+len(p.groups):]
		if len(actions) == 0 || !send[bool](actions[0], sel("isSeparatorItem")) {
			t.Fatal("group section is not followed by a separator")
		}
		actions = actions[1:]
		wantActions := []i18n.Key{i18n.PanelNewGroup, i18n.PanelRenameGroup, i18n.PanelDeleteGroup}
		if len(actions) != len(wantActions) {
			t.Fatalf("action items = %d, want %d", len(actions), len(wantActions))
		}
		for index, item := range actions {
			if got, want := goString(item.Send(sel("title"))), i18n.T(wantActions[index]); got != want {
				t.Errorf("action %d title = %q, want %q", index, got, want)
			}
			if item.Send(sel("image")) == 0 {
				t.Errorf("action %d has no icon", index)
			}
			wantEnabled := index == 0
			if got := send[bool](item, sel("isEnabled")); got != wantEnabled {
				t.Errorf("action %d enabled = %v, want %v", index, got, wantEnabled)
			}
		}
	})
}

// TestFilterMenuChecksActiveFilterAndGroup guards the menu checkmarks: the
// active category and the "all groups" entry are marked independently.
func TestFilterMenuChecksActiveFilterAndGroup(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		objc.ID(class("NSApplication")).Send(sel("sharedApplication"))

		p := &Panel{groups: []presentation.GroupOption{{ID: "g1", Name: "工作"}}}
		check := func(menu objc.ID, index int) bool {
			return send[int64](filterMenuItems(menu)[index], sel("state")) == 1
		}
		menu := func() objc.ID { return p.buildFilterMenu() }

		m := menu()
		if !check(m, 0) {
			t.Error("all category is not checked without a filter")
		}
		if !check(m, len(panelFilters)+1) {
			t.Error("all groups is not checked without a group")
		}
		m.Send(sel("release"))

		p.filterValue = "text"
		m = menu()
		if !check(m, 1) || check(m, 0) {
			t.Error("text category checkmark does not follow the filter")
		}
		m.Send(sel("release"))

		p.filterValue = ""
		p.groupID = "g1"
		m = menu()
		if check(m, 0) {
			t.Error("all category stays checked while a group is active")
		}
		if !check(m, len(panelFilters)+1+1) {
			t.Error("active group is not checked")
		}
		if check(m, len(panelFilters)+1) {
			t.Error("all groups stays checked while a group is active")
		}
		m.Send(sel("release"))
	})
}
