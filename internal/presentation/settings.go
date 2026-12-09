package presentation

// SettingsValues is the view state of the settings window.
type SettingsValues struct {
	TrayIcon               bool
	AutoStart              bool
	Theme                  string
	Language               string
	DataDir                string
	CanRestoreDataDir      bool
	CopyPlain              bool
	CopyThenHideWindow     bool
	CopySound              bool
	AutoPaste              string
	AutoFavorite           bool
	ShowOriginalPreview    bool
	DeleteNormal           string
	DeleteFavorite         string
	DeletePinned           string
	Sort                   string
	WindowPosition         string
	CaptureOrder           []string
	MaxTextMB              uint32
	MaxImageMB             uint32
	TextMaxLines           uint32
	ImageMaxHeight         uint32
	FileMaxCount           uint32
	ScrollToTopOnOpen      bool
	RangeOnOpen            string
	CategoryOnOpen         string
	GroupOnOpen            string
	SearchClear            bool
	Groups                 []SettingsGroup
	Retention              string
	MaxCount               uint32
	CollectSecrets         bool
	RedactSecrets          bool
	Apps                   []SettingsApp
	OpenClipboardShortcut  string
	OpenPreferenceShortcut string
	SpacePreview           bool
	LogLevel               string
}

// SettingsApp is one row in the source application list.
type SettingsApp struct {
	ID       string
	Name     string
	IconPath string
	Mode     string
}

// SettingsAppSelection is one application's chosen source-app mode.
type SettingsAppSelection struct {
	ID   string
	Name string
	Mode string
}

// SettingsGroup is one clipboard group offered by the selection control.
type SettingsGroup struct {
	ID   string
	Name string
}

// SettingsChange is one settings control's new value.
type SettingsChange struct {
	Path  string
	Value any
}
