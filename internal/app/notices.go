package app

import "github.com/EcoPasteHub/EcoPaste/internal/native/macos"

// Keep the native UI boundary replaceable in worker tests without an AppKit loop.
var showNotice = macos.ShowNotice
