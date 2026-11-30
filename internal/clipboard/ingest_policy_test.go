package clipboard

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EcoPasteHub/EcoPaste/internal/database"
	"github.com/EcoPasteHub/EcoPaste/internal/settings"
	"github.com/EcoPasteHub/EcoPaste/internal/storage"
)

func TestBuildItemSecretPolicyAcrossRepresentations(t *testing.T) {
	pngBytes := ingestFixturePNG(t)
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := "sk-" + strings.Repeat("z", 32)
	for _, representation := range []struct {
		name    string
		payload Payload
		order   []settings.CaptureKind
		kind    database.Kind
		subKind database.SubKind
	}{
		{name: "plain", kind: database.KindText},
		{name: "html", payload: Payload{HTML: "<b>content</b>"}, kind: database.KindText, subKind: database.SubHTML},
		{name: "rtf", payload: Payload{RTF: "{\\rtf1 content}"}, kind: database.KindText, subKind: database.SubRTF},
		{name: "files", payload: Payload{Files: []string{file}, HTML: "<b>content</b>", PNG: pngBytes}, kind: database.KindFiles},
		{name: "image", payload: Payload{PNG: pngBytes, HTML: "<b>content</b>"}, kind: database.KindImage},
		{name: "text first", payload: Payload{Files: []string{file}, PNG: pngBytes, HTML: "<b>content</b>"},
			order: []settings.CaptureKind{settings.CaptureText}, kind: database.KindText},
		{name: "rtf first", payload: Payload{HTML: "<b>content</b>", RTF: "{\\rtf1 content}", PNG: pngBytes},
			order: []settings.CaptureKind{settings.CaptureRTF}, kind: database.KindText, subKind: database.SubRTF},
	} {
		for _, collect := range []bool{false, true} {
			for _, sensitive := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/collect=%t/secret=%t", representation.name, collect, sensitive), func(t *testing.T) {
					cfg := settings.Default().Clipboard
					cfg.Capture.Order = representation.order
					cfg.Sensitive.CollectSecrets = collect
					resources := t.TempDir()
					service := &Service{Images: storage.NewImageStore(resources)}
					payload := representation.payload
					payload.Text = " ordinary text "
					if sensitive {
						payload.Text = " \n" + secret + "\n "
					}
					source := SourceApp{ID: "com.example.editor"}
					item, err := service.buildItem(payload, source, cfg)
					if err != nil {
						t.Fatal(err)
					}
					if sensitive && !collect {
						if item != nil {
							t.Fatal("blocked secret produced an item")
						}
						entries, err := os.ReadDir(resources)
						if err != nil || len(entries) != 0 {
							t.Fatalf("blocked payload wrote image resources: entries=%d err=%v", len(entries), err)
						}
						return
					}
					if item == nil || item.Kind != representation.kind {
						t.Fatalf("selected item does not have kind %q", representation.kind)
					}
					if representation.subKind == "" {
						if item.SubKind != nil {
							t.Fatal("unexpected text subtype")
						}
					} else if item.SubKind == nil || *item.SubKind != representation.subKind {
						t.Fatalf("selected item does not have subtype %q", representation.subKind)
					}
					if item.IsSensitive != (sensitive && representation.kind == database.KindText) {
						t.Fatal("selected representation has an incorrect sensitivity flag")
					}
					if item.SourceAppID == nil || *item.SourceAppID != source.ID {
						t.Fatal("selected representation lost its source")
					}
					if item.Kind == database.KindText && (item.SearchText == nil || *item.SearchText != strings.TrimSpace(payload.Text)) {
						t.Fatal("text representation lost its trimmed plain fallback")
					}
				})
			}
		}
	}
}

func TestBuildItemSecretPolicyPrecedesImageErrors(t *testing.T) {
	secret := "sk-" + strings.Repeat("z", 32)
	for _, collect := range []bool{false, true} {
		t.Run(fmt.Sprintf("collect=%t", collect), func(t *testing.T) {
			cfg := settings.Default().Clipboard
			cfg.Sensitive.CollectSecrets = collect
			service := &Service{Images: storage.NewImageStore(t.TempDir())}
			item, err := service.buildItem(Payload{Text: secret, PNG: []byte("invalid PNG")}, SourceApp{}, cfg)
			if item != nil {
				t.Fatal("invalid PNG produced an item")
			}
			if collect && err == nil {
				t.Fatal("allowed image lost its decode error")
			}
			if !collect && err != nil {
				t.Fatal("blocked secret reached image decoding")
			}
		})
	}
}

func TestBuildItemTextLimitsPreserveRepresentationChoice(t *testing.T) {
	large := strings.Repeat("a", 1024*1024+1)
	secret := "sk-" + strings.Repeat("z", 32)
	for _, test := range []struct {
		name     string
		payload  Payload
		wantItem bool
	}{
		{name: "oversized plain", payload: Payload{Text: large}},
		{name: "oversized html does not fall through", payload: Payload{Text: "plain", HTML: large}},
		{name: "oversized rtf does not fall through", payload: Payload{Text: "plain", RTF: large}},
		{name: "html limits use content", payload: Payload{Text: large + " " + secret, HTML: "<b>content</b>"}, wantItem: true},
		{name: "rtf limits use content", payload: Payload{Text: large + " " + secret, RTF: "{\\rtf1 content}"}, wantItem: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := settings.Default().Clipboard
			cfg.Capture.MaxTextMB = 1
			item, err := (&Service{}).buildItem(test.payload, SourceApp{}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if (item != nil) != test.wantItem {
				t.Fatalf("item present=%t, want %t", item != nil, test.wantItem)
			}
			if item != nil && !item.IsSensitive {
				t.Fatal("large plain fallback lost its sensitivity flag")
			}
		})
	}
}

func ingestFixturePNG(tb testing.TB) []byte {
	tb.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		tb.Fatal(err)
	}
	return data.Bytes()
}
