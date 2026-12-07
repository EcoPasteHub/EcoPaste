package update

import (
	"context"
	"errors"
	"log/slog"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

// CheckNow asks the platform updater for a newer release. Sparkle owns
// its download, signature verification, install and restart on macOS.
func CheckNow(cx *core.Scope) {
	parent := cx.Context()
	progress := macos.ShowNotice(macos.Notice{Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeUpdateChecking)})
	cx.CheckForUpdates(false, func(result core.UpdateCheck) {
		if result.Shown || parent.Err() != nil || errors.Is(result.Err, context.Canceled) {
			progress.Dismiss()
			return
		}
		if result.Err != nil {
			slog.Error("check for updates", "module", "update", "error", result.Err)
		}
		title, message := Describe(result, macos.AppVersion())
		if result.Err == nil && result.Version != "" && result.URL != "" {
			progress.Dismiss()
			if macos.Confirm(title, message, i18n.T(i18n.UpdateOpenDownload)) {
				if err := macos.OpenURL(result.URL); err != nil {
					macos.ShowNotice(macos.Notice{Kind: macos.NoticeError,
						Title: i18n.T(i18n.UpdateCheckFailedTitle), Message: err.Error()})
				}
			}
			return
		}
		kind := macos.NoticeSuccess
		if result.Err != nil {
			kind = macos.NoticeError
		} else if result.Version != "" {
			kind = macos.NoticeInfo
		}
		progress.Update(macos.Notice{Kind: kind, Title: title, Message: message})
	})
}

// Describe turns an updater answer into the feedback shown where the
// platform does not own the update window.
func Describe(result core.UpdateCheck, fallbackVersion string) (title, message string) {
	current := result.Current
	if current == "" {
		current = fallbackVersion
	}
	switch {
	case result.Err != nil:
		return i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody)
	case result.Version == "":
		return i18n.T(i18n.UpdateUpToDateTitle), i18n.Tf(i18n.UpdateUpToDateBody, current)
	default:
		return i18n.T(i18n.UpdateAvailableTitle),
			i18n.Tf(i18n.UpdateAvailableBody, result.Version, current)
	}
}
