package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/EcoPasteHub/EcoPaste/internal/settings"
	"github.com/EcoPasteHub/EcoPaste/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type trayMenu struct {
	app           *core.Scope
	runtime       *clipboardRuntime
	store         *settings.Store
	showPanel     func()
	openSettings  func()
	shortcuts     func() (string, string)
	reloadHotkeys func() error
}

func (t trayMenu) items() []desktop.MenuItem {
	hotKey, preferenceHotKey := t.shortcuts()
	pauseLabel := i18n.T(i18n.TrayPause)
	if t.runtime != nil && t.runtime.watcher.Paused() {
		pauseLabel = i18n.T(i18n.TrayResume)
	}
	return []desktop.MenuItem{
		{Label: i18n.T(i18n.TrayShow), Shortcut: hotKey, OnSelect: t.showPanel},
		{Label: pauseLabel, Disabled: t.runtime == nil, OnSelect: t.togglePause},
		{Label: i18n.T(i18n.TrayReadClipboard), OnSelect: t.readClipboard},
		{Label: i18n.T(i18n.TraySettings), Shortcut: preferenceHotKey, OnSelect: t.openSettings},
		{Separator: true},
		{Label: i18n.T(i18n.TrayExportBackup), OnSelect: func() {
			exportBackupWithUI(t.app, t.runtime)
		}},
		{Label: i18n.T(i18n.TrayImportBackup), OnSelect: func() {
			importBackupWithUI(t.app, t.runtime, t.store, t.reloadHotkeys)
		}},
		{Label: i18n.T(i18n.TrayClearHistory), OnSelect: t.clearHistory},
		{Separator: true},
		{Label: i18n.T(i18n.TrayStorageUsage), OnSelect: t.showStorageUsage},
		{Label: i18n.T(i18n.TrayCleanCache), OnSelect: t.cleanCache},
		{Label: i18n.T(i18n.TrayOpenDataDir), OnSelect: func() {
			if t.runtime == nil {
				return
			}
			if err := macos.OpenPath(t.runtime.paths.Root); err != nil {
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.OpenDataDirFailed), Message: err.Error()})
			}
		}},
		{Label: i18n.T(i18n.TrayOpenLogs), OnSelect: func() {
			if t.runtime == nil {
				return
			}
			if err := macos.OpenPath(t.runtime.paths.Logs); err != nil {
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.OpenLogsFailed), Message: err.Error()})
			}
		}},
		{Separator: true},
		{Label: i18n.T(i18n.TraySource), OnSelect: func() {
			if err := macos.OpenURL(macos.SourceURL); err != nil {
				slog.Error("open source page", "module", "app.tray", "error", err)
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.NoticeOperationFailed), Message: err.Error()})
			}
		}},
		{Label: i18n.T(i18n.TrayCheckUpdates), OnSelect: func() { update.CheckNow(t.app) }},
		{Label: i18n.Tf(i18n.TrayVersion, macos.AppVersion()), Disabled: true},
		{Label: i18n.T(i18n.TrayRestart), OnSelect: func() { desktop.Restart(t.app) }},
		{Separator: true},
		{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: t.app.Quit},
	}
}

func (t trayMenu) togglePause() {
	if t.runtime != nil {
		watcher := t.runtime.watcher
		watcher.SetPaused(!watcher.Paused())
	}
}

func (t trayMenu) readClipboard() {
	if t.runtime == nil {
		return
	}
	parent := t.runtime.ctx
	progress := showNotice(macos.Notice{ID: clipboardReadNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeClipboardReading)})
	go func() {
		ctx, cancel := context.WithTimeout(parent, 30*time.Second)
		defer cancel()
		err := t.runtime.readClipboard(ctx)
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("read clipboard", "module", "app.tray", "error", err)
		}
		t.app.Post(func() {
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.NoticeClipboardReadFailed), Message: err.Error()})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.NoticeClipboardRead)})
		})
	}()
}

func (t trayMenu) clearHistory() {
	if t.runtime == nil {
		return
	}
	choice := macos.ConfirmClearHistory()
	if choice == macos.ClearHistoryCancel {
		return
	}
	parent := t.runtime.ctx
	progress := showNotice(macos.Notice{ID: historyClearNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeHistoryClearing)})
	go func() {
		err := runWithTimeout(t.runtime, time.Minute, func(ctx context.Context, rt *clipboardRuntime) error {
			return rt.clearHistory(ctx, choice == macos.ClearHistoryAll)
		})
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("clear history", "module", "app.tray", "error", err)
		}
		t.app.Post(func() {
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.NoticeOperationFailed), Message: err.Error()})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.NoticeHistoryCleared)})
		})
	}()
}

func (t trayMenu) showStorageUsage() {
	if t.runtime == nil {
		return
	}
	parent := t.runtime.ctx
	progress := showNotice(macos.Notice{ID: storageUsageNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeStorageMeasuring)})
	go func() {
		usage, err := t.runtime.storageUsage()
		t.app.Post(func() {
			if parent.Err() != nil || errors.Is(err, context.Canceled) {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.StorageUsageFailed), Message: err.Error()})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeInfo, Title: i18n.T(i18n.StorageUsageTitle),
				Message: i18n.Tf(i18n.StorageUsageBody,
					formatBytes(usage.Database), formatBytes(usage.Resource),
					formatBytes(usage.Config), formatBytes(usage.Total)), Duration: 8 * time.Second})
		})
	}()
}

func (t trayMenu) cleanCache() {
	if t.runtime == nil || !macos.Confirm(i18n.T(i18n.CleanCacheTitle),
		i18n.T(i18n.CleanCacheBody), i18n.T(i18n.CleanCacheConfirm)) {
		return
	}
	parent := t.runtime.ctx
	progress := showNotice(macos.Notice{ID: cacheCleanNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeCacheCleaning)})
	go func() {
		ctx, cancel := context.WithTimeout(parent, time.Minute)
		defer cancel()
		files, freed, err := t.runtime.cleanCache(ctx)
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			progress.Dismiss()
			return
		}
		t.app.Post(func() {
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.CleanCacheFailed), Message: err.Error()})
				return
			}
			if files == 0 {
				progress.Update(macos.Notice{Kind: macos.NoticeInfo,
					Title: i18n.T(i18n.CleanCacheEmptyTitle), Message: i18n.T(i18n.CleanCacheEmptyBody)})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.CleanCacheDoneTitle),
				Message: i18n.Tf(i18n.CleanCacheDoneBody, files, formatBytes(freed))})
		})
	}()
}
