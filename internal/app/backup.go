package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/EcoPasteHub/EcoPaste/internal/backup"
	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/logging"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/EcoPasteHub/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// exportBackupWithUI runs the export chooser, password prompt and save
// panel shared by the tray and settings window.
func exportBackupWithUI(app *core.Scope, runtime *clipboardRuntime) {
	if runtime == nil {
		return
	}
	mode := backup.ModePlain
	password := ""
	switch macos.ChooseBackupExport() {
	case macos.BackupExportCancel:
		return
	case macos.BackupExportEncrypted:
		var confirmed bool
		password, confirmed = macos.PromptPassword(i18n.T(i18n.BackupPasswordTitle),
			i18n.T(i18n.BackupPasswordBody))
		if !confirmed {
			return
		}
		if password == "" {
			showNotice(macos.Notice{Kind: macos.NoticeWarning,
				Title: i18n.T(i18n.BackupExportFailed), Message: i18n.T(i18n.BackupPasswordRequired)})
			return
		}
		mode = backup.ModeEncrypted
	case macos.BackupExportPlain:
		if !macos.Confirm(i18n.T(i18n.BackupUnencryptedTitle),
			i18n.T(i18n.BackupUnencryptedBody), i18n.T(i18n.BackupUnencryptedConfirm)) {
			return
		}
	}
	path, ok := macos.SavePanel(
		fmt.Sprintf("EcoPaste-%s.ecopastebak", time.Now().Format("2006-01-02")),
		i18n.T(i18n.BackupExportPanelTitle))
	if !ok {
		return
	}
	runBackupExport(app, runtime, path, mode, password)
}

// importBackupWithUI asks for an archive and applies the shared import
// flow.
func importBackupWithUI(app *core.Scope, runtime *clipboardRuntime, store *settings.Store, reloadHotkeys func() error) {
	if runtime == nil {
		return
	}
	path, ok := macos.OpenBackupPanel(i18n.T(i18n.BackupImportPanelTitle))
	if !ok {
		return
	}
	runBackupImport(app, runtime, path, store, reloadHotkeys)
}

func runBackupExport(app *core.Scope, runtime *clipboardRuntime, path string, mode backup.Mode, password string) {
	parent := runtime.ctx
	progress := showNotice(macos.Notice{ID: backupExportNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeBackupExporting)})
	go func() {
		ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
		defer cancel()
		result, err := backup.Export(ctx, backup.Source{
			Database:   runtime.db,
			Resources:  runtime.paths.Resources,
			Settings:   filepath.Join(runtime.paths.Config, settings.FileName),
			AppName:    "EcoPaste",
			AppVersion: macos.AppVersion(),
		}, path, backup.ExportOptions{Mode: mode, Password: password})
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("export backup", "module", "app.backup", "error", err)
		} else {
			slog.Info("exported backup", "module", "app.backup", "items", result.Items, "bytes", result.TotalBytes)
		}
		app.Post(func() {
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.BackupExportFailed), Message: err.Error()})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.BackupExportedTitle),
				Message: i18n.Tf(i18n.BackupExportedBody, result.Path, result.Items, formatBytes(result.TotalBytes))})
		})
	}()
}

// runBackupImport asks how to apply a backup. Merge updates the running app;
// overwrite stages a replacement for the next launch.
func runBackupImport(app *core.Scope, runtime *clipboardRuntime, path string, store *settings.Store, reloadHotkeys func() error) {
	if runtime == nil {
		return
	}
	mode, err := backup.Inspect(path)
	if err != nil {
		slog.Error("inspect backup", "module", "app.backup", "error", err)
		showNotice(macos.Notice{Kind: macos.NoticeError,
			Title: i18n.T(i18n.BackupImportFailed), Message: err.Error()})
		return
	}
	password := ""
	if mode == backup.ModeEncrypted {
		var confirmed bool
		password, confirmed = macos.PromptPassword(i18n.T(i18n.BackupPasswordTitle), i18n.T(i18n.BackupPasswordBody))
		if !confirmed {
			return
		}
	}
	switch macos.ChooseBackupImport() {
	case macos.BackupImportCancel:
		return
	case macos.BackupImportMerge:
		runBackupMerge(app, runtime, path, password, store, reloadHotkeys)
		return
	}
	if !macos.Confirm(i18n.T(i18n.BackupOverwriteTitle),
		i18n.T(i18n.BackupOverwriteBody), i18n.T(i18n.BackupOverwriteConfirm)) {
		return
	}
	runBackupOverwrite(app, runtime, path, password)
}

func runBackupOverwrite(app *core.Scope, runtime *clipboardRuntime, path, password string) {
	// Staging replaces one shared pending directory; keep repeated requests
	// from racing while the graph remains responsive during extraction.
	if !runtime.backupOverwritePending.CompareAndSwap(false, true) {
		return
	}
	parent := runtime.ctx
	progress := showNotice(macos.Notice{ID: backupOverwriteNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeBackupImporting)})
	go func() {
		_, err := runWithTimeoutValue(runtime, 10*time.Minute, func(ctx context.Context, rt *clipboardRuntime) (backup.ImportPlan, error) {
			return backup.StageImport(ctx, path, password, rt.paths.State)
		})
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			runtime.backupOverwritePending.Store(false)
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("stage backup import", "module", "app.backup", "error", err)
		}
		app.Post(func() {
			defer runtime.backupOverwritePending.Store(false)
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.BackupImportFailed), Message: err.Error()})
				return
			}
			progress.Dismiss()
			desktop.Restart(app)
		})
	}()
}

func runBackupMerge(app *core.Scope, runtime *clipboardRuntime, path, password string, store *settings.Store, reloadHotkeys func() error) {
	parent := runtime.ctx
	progress := showNotice(macos.Notice{ID: backupMergeNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeBackupMerging)})
	go func() {
		ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
		defer cancel()
		result, err := backup.Merge(ctx, path, password, runtime.db, runtime.paths.Resources)
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("merge backup", "module", "app.backup", "error", err)
			app.Post(func() {
				if parent.Err() != nil {
					progress.Dismiss()
					return
				}
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.BackupMergeFailed), Message: err.Error()})
			})
			return
		}
		var (
			next        settings.Settings
			settingsErr error
		)
		if store != nil && len(result.Settings) > 0 {
			next, settingsErr = store.Update(result.Settings)
			if settingsErr == nil {
				settingsErr = logging.Configure(logging.Level(next.Logging.Level))
			}
			if settingsErr != nil {
				slog.Error("apply imported settings", "module", "app.backup", "error", settingsErr)
			}
		}
		slog.Info("merged backup", "module", "app.backup", "items", result.Items, "skipped", result.Skipped,
			"resources", result.Resources)
		app.Post(func() {
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			switch {
			case settingsErr != nil:
				progress.Update(macos.Notice{Kind: macos.NoticeWarning,
					Title: i18n.T(i18n.BackupMergedNoSettings), Message: settingsErr.Error()})
			case store == nil:
				progress.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.BackupMergedTitle),
					Message: mergeSummary(result) + "\n" + i18n.T(i18n.BackupMergedSettingsNote)})
			default:
				if err := macos.SetAppearance(string(next.Appearance.Theme)); err != nil {
					slog.Error("sync imported appearance", "module", "app.backup", "error", err)
				}
				if err := macos.SyncAutostart(next.General.AutoStart); err != nil {
					slog.Error("sync imported autostart setting", "module", "app.backup", "error", err)
				}
				summary := mergeSummary(result)
				kind := macos.NoticeSuccess
				if reloadHotkeys != nil {
					if err := reloadHotkeys(); err != nil {
						summary += "\n" + i18n.T(i18n.BackupShortcutFailed) + err.Error()
						kind = macos.NoticeWarning
					}
				}
				progress.Update(macos.Notice{Kind: kind, Title: i18n.T(i18n.BackupMergedDoneTitle), Message: summary})
			}
			runtime.Signal()
		})
	}()
}

func mergeSummary(result backup.MergeResult) string {
	return i18n.Tf(i18n.BackupMergeSummary, result.Items, result.Skipped, result.Resources)
}

// firstBackupPath picks the first .ecopastebak file the system opened.
func firstBackupPath(paths []string) (string, bool) {
	for _, path := range paths {
		if strings.EqualFold(filepath.Ext(path), ".ecopastebak") {
			return path, true
		}
	}
	return "", false
}
