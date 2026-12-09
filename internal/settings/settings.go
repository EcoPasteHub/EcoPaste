package settings

import "github.com/ayangweb/EcoPaste/internal/capture"

// Settings mirrors config/settings.json. Omitted fields take their defaults.
type Settings struct {
	General    General    `json:"general"`
	Appearance Appearance `json:"appearance"`
	Shortcuts  Shortcuts  `json:"shortcuts"`
	Clipboard  Clipboard  `json:"clipboard"`
	Logging    Logging    `json:"logging"`
}

type Logging struct {
	Level LogLevel `json:"level"`
}

type LogLevel string

const (
	LogLevelAll   LogLevel = "all"
	LogLevelError LogLevel = "error"
	LogLevelWarn  LogLevel = "warn"
	LogLevelInfo  LogLevel = "info"
	LogLevelDebug LogLevel = "debug"
)

type General struct {
	AutoStart bool `json:"autoStart"`
	TrayIcon  bool `json:"trayIcon"`
}

type Appearance struct {
	Theme    Theme    `json:"theme"`
	Language Language `json:"language"`
}

type Theme string

const (
	ThemeAuto  Theme = "auto"
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
)

type Language string

const (
	LanguageAuto Language = "auto"
	LanguageZhCN Language = "zh-CN"
	LanguageEnUS Language = "en-US"
)

type Shortcuts struct {
	OpenClipboard  string `json:"openClipboard"`
	OpenPreference string `json:"openPreference"`
}

type Clipboard struct {
	Capture   Capture   `json:"capture"`
	Content   Content   `json:"content"`
	Display   Display   `json:"display"`
	Sensitive Sensitive `json:"sensitive"`
	History   History   `json:"history"`
	Search    Search    `json:"search"`
	Window    Window    `json:"window"`
	Preview   Preview   `json:"preview"`
	Feedback  Feedback  `json:"feedback"`
}

type Capture struct {
	MaxTextMB  uint32         `json:"maxTextMb"`
	MaxImageMB uint32         `json:"maxImageMb"`
	Order      []capture.Kind `json:"order"`
}

type Content struct {
	AutoPaste           AutoPaste      `json:"autoPaste"`
	CopyPlain           bool           `json:"copyPlain"`
	CopyThenHideWindow  bool           `json:"copyThenHideWindow"`
	ShowOriginalPreview bool           `json:"showOriginalPreview"`
	DeleteNormal        DeleteBehavior `json:"deleteNormal"`
	DeleteFavorite      DeleteBehavior `json:"deleteFavorite"`
	DeletePinned        DeleteBehavior `json:"deletePinned"`
	AutoFavorite        bool           `json:"autoFavorite"`
	Sort                Sort           `json:"sort"`
}

// DeleteBehavior is how one item category responds to a delete request.
type DeleteBehavior string

const (
	// DeleteBehaviorDirect deletes without a confirmation dialog.
	DeleteBehaviorDirect DeleteBehavior = "direct"
	// DeleteBehaviorConfirm asks the user before deleting.
	DeleteBehaviorConfirm DeleteBehavior = "confirm"
	// DeleteBehaviorForbidden hides the delete action for this category.
	DeleteBehaviorForbidden DeleteBehavior = "forbidden"
)

type AutoPaste string

const (
	AutoPasteDisabled         AutoPaste = "disabled"
	AutoPasteSingleClickPaste AutoPaste = "singleClickPaste"
	AutoPasteDoubleClickPaste AutoPaste = "doubleClickPaste"
	AutoPasteSingleClickCopy  AutoPaste = "singleClickCopy"
	AutoPasteDoubleClickCopy  AutoPaste = "doubleClickCopy"
)

type Sort string

const (
	SortCreatedAt Sort = "createdAtDesc"
	SortUpdatedAt Sort = "updatedAtDesc"
	SortUseCount  Sort = "useCountDesc"
)

type Display struct {
	TextMaxLines   uint8  `json:"textMaxLines"`
	ImageMaxHeight uint16 `json:"imageMaxHeight"`
	FileMaxCount   uint8  `json:"fileMaxCount"`
}

type Sensitive struct {
	CollectSecrets bool `json:"collectSecrets"`
	RedactSecrets  bool `json:"redactSecrets"`
}

type History struct {
	Retention Retention `json:"retention"`
	MaxCount  uint32    `json:"maxCount"`
}

type Retention struct {
	Value uint32        `json:"value"`
	Unit  RetentionUnit `json:"unit"`
}

type RetentionUnit string

const (
	RetentionHours   RetentionUnit = "hours"
	RetentionDays    RetentionUnit = "days"
	RetentionWeeks   RetentionUnit = "weeks"
	RetentionMonths  RetentionUnit = "months"
	RetentionForever RetentionUnit = "forever"
)

type Search struct {
	ClearOnHide bool `json:"clearOnHide"`
}

type Window struct {
	Position             WindowPosition `json:"position"`
	ScrollToTopOnOpen    bool           `json:"scrollToTopOnOpen"`
	SelectRangeOnOpen    RangeSelection `json:"selectRangeOnOpen"`
	SelectCategoryOnOpen CategorySelect `json:"selectCategoryOnOpen"`
	SelectGroupOnOpen    string         `json:"selectGroupOnOpen"`
}

type WindowPosition string

const (
	PositionRemember     WindowPosition = "remember"
	PositionFollowCursor WindowPosition = "followCursor"
	PositionCenter       WindowPosition = "center"
)

type RangeSelection string

const (
	RangePreserve RangeSelection = "preserve"
	RangeAll      RangeSelection = "all"
	RangeFavorite RangeSelection = "favorite"
)

type CategorySelect string

const (
	CategoryPreserve CategorySelect = "preserve"
	CategoryAll      CategorySelect = "all"
	CategoryText     CategorySelect = "text"
	CategoryImage    CategorySelect = "image"
	CategoryFiles    CategorySelect = "files"
)

type Preview struct {
	SpaceEnabled bool `json:"spaceEnabled"`
}

type Feedback struct {
	CopySound bool `json:"copySound"`
}

// Default returns the published defaults.
func Default() Settings {
	return Settings{
		General:    General{TrayIcon: true},
		Appearance: Appearance{Theme: ThemeAuto, Language: LanguageAuto},
		Shortcuts:  Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+X"},
		Clipboard: Clipboard{
			Capture: Capture{
				MaxTextMB: 4, MaxImageMB: 100,
				Order: capture.DefaultOrder(),
			},
			Content: Content{
				AutoPaste:           AutoPasteDoubleClickPaste,
				ShowOriginalPreview: true,
				DeleteNormal:        DeleteBehaviorConfirm,
				DeleteFavorite:      DeleteBehaviorForbidden,
				DeletePinned:        DeleteBehaviorForbidden,
				Sort:                SortUpdatedAt,
			},
			Display:   Display{TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3},
			Sensitive: Sensitive{CollectSecrets: true, RedactSecrets: true},
			History:   History{Retention: Retention{Unit: RetentionForever}, MaxCount: 0},
			Search:    Search{ClearOnHide: true},
			Window: Window{
				Position:             PositionFollowCursor,
				ScrollToTopOnOpen:    true,
				SelectRangeOnOpen:    RangePreserve,
				SelectCategoryOnOpen: CategoryPreserve,
				SelectGroupOnOpen:    "preserve",
			},
			Preview:  Preview{SpaceEnabled: true},
			Feedback: Feedback{CopySound: false},
		},
		Logging: Logging{Level: LogLevelError},
	}
}
