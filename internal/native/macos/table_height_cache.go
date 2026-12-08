//go:build darwin

package macos

import "github.com/ayangweb/EcoPaste/internal/i18n"

// rowHeightKey captures every input to historyRowHeight that changes its
// result. A reload usually shifts the same cards by one position; matching
// keys let the panel reuse AppKit's text measurements instead of laying out
// every visible row again on the main thread.
type rowHeightKey struct {
	width        float64
	title        string
	preview      string
	note         string
	imagePath    string
	imageWidth   int
	imageHeight  int
	files        int
	textLines    int
	imageMax     int
	showOriginal bool
	language     i18n.Language
}

func historyRowHeightKey(row HistoryRow, display PanelDisplay, width float64) rowHeightKey {
	files := len(row.Files)
	if files > maxRowFiles {
		files = maxRowFiles
	}
	return rowHeightKey{
		width:        width,
		title:        row.Title,
		preview:      row.Preview,
		note:         row.Note,
		imagePath:    row.ImagePath,
		imageWidth:   row.ImageWidth,
		imageHeight:  row.ImageHeight,
		files:        files,
		textLines:    display.TextMaxLines,
		imageMax:     display.ImageMaxHeight,
		showOriginal: display.ShowOriginal,
		language:     i18n.Current(),
	}
}

// measureRowHeights returns the height of every row at the panel's current
// width. It keeps the cache bounded to the rows that remain mounted, so a
// replacement never retains measurements for a previous list.
func (p *Panel) measureRowHeights(rows []HistoryRow) []float64 {
	width := p.rowWidth()
	heights := make([]float64, len(rows))
	cache := make(map[rowHeightKey]float64, len(rows))
	for index, row := range rows {
		key := historyRowHeightKey(row, p.display, width)
		height, ok := p.rowHeightCache[key]
		if !ok {
			height = historyRowHeight(row, p.display, width)
		}
		heights[index] = height
		cache[key] = height
	}
	p.rowHeightCache = cache
	p.rowHeightsWidth = width
	return heights
}
