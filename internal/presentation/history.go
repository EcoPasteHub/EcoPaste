// Package presentation defines data shared by app models and native views.
package presentation

// HistoryFile is one file entry a files card lists on its own line.
type HistoryFile struct {
	Name     string
	IconPath string
	IsDir    bool
	IsImage  bool
	Missing  bool
}

// HistoryRow is one history card ready for presentation.
type HistoryRow struct {
	ID             string
	GroupID        string
	Kind           string
	SubKind        string
	Title          string
	Preview        string
	Detail         string
	SourceIconPath string
	ImagePath      string
	ImageWidth     int
	ImageHeight    int
	Files          []HistoryFile
	Note           string
	Favorite       bool
	Pinned         bool
	CanDelete      bool
	DeleteConfirm  bool
}

// DragPayload contains the representations offered when a history row is dragged.
// Files remain separate items; text keeps its rich representations.
type DragPayload struct {
	Text      string
	HTML      string
	RTF       string
	ImageData []byte
	Files     []string
}

// PreviewContent is the content shown by a history preview.
type PreviewContent struct {
	Active     bool
	Kind       string
	Title      string
	Meta       string
	Text       string
	RichText   string
	RichFormat string
	ImagePath  string
}

// NoteSave is the note editor's save event.
type NoteSave struct {
	ID   string
	Text string
}

// PanelBehavior controls query persistence and interaction handling when the
// panel opens and hides. Paste says whether a single or double click pastes
// instead of copying; native renderers that only handle activation may ignore
// it.
type PanelBehavior struct {
	ClearOnHide  bool
	SpacePreview bool
	SingleClick  bool
	DoubleClick  bool
	Paste        bool
}

// GroupOption is one custom group in the panel toolbar and item menu.
type GroupOption struct {
	ID   string
	Name string
}

// PanelDisplay is the list density configured in settings.
type PanelDisplay struct {
	TextMaxLines   int
	ImageMaxHeight int
	FileMaxCount   int
	ShowOriginal   bool
}
