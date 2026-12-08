package app

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// loadSourceApps presents the stored permissions and running applications to
// the settings window. Applications without a stored permission appear only
// while they are running.
func (m *settingsModel) loadSourceApps() []macos.SettingsApp {
	if m.listSourceApps == nil {
		return nil
	}
	apps, err := m.listSourceApps()
	if err != nil {
		return nil
	}
	out := make([]macos.SettingsApp, 0, len(apps))
	for _, app := range apps {
		iconPath := ""
		if app.IconFile != nil && m.appIconPath != nil {
			iconPath = m.appIconPath(*app.IconFile)
		}
		mode := app.Mode
		if mode == "" {
			mode = sourceapp.ModeAllowed
		}
		out = append(out, macos.SettingsApp{
			ID: app.ID, Name: app.Name, IconPath: iconPath, Mode: string(mode),
		})
	}
	return out
}

// applySourceAppMode stores one application's mode in the permission table.
// An existing record is never deleted, so opting back into capture keeps the
// user origin instead of looking like a seeded default.
func (m *settingsModel) applySourceAppMode(value any) error {
	selection, ok := value.(macos.SettingsAppSelection)
	if !ok || selection.ID == "" {
		return i18n.Error(i18n.ErrorInvalidSourceApp)
	}
	mode := sourceapp.Mode(selection.Mode)
	if !sourceapp.IsMode(mode) || m.setSourceAppMode == nil {
		return i18n.Error(i18n.ErrorInvalidSourceApp)
	}
	return m.setSourceAppMode(selection.ID, selection.Name, mode)
}

func (m *settingsModel) resetSourceAppPermissions() error {
	if m.resetSourceApps == nil {
		return nil
	}
	return m.resetSourceApps()
}
