package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// loadSourceAppPolicy seeds the system defaults, imports rules written before
// permissions moved into SQLite, then builds the in-memory policy used by
// capture and shortcut handling.
func loadSourceAppPolicy(ctx context.Context, db *database.DB, settingsPath string) (*sourceapp.Policy, error) {
	// Legacy rules go first: a user choice must win over the seeded default
	// for the same application on the migration run.
	if err := db.SeedSourceAppPermissions(ctx, legacySourceAppPermissions(settingsPath)); err != nil {
		return nil, err
	}
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		return nil, err
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		return nil, err
	}
	policy := sourceapp.NewPolicy()
	policy.Replace(permissions)
	return policy, nil
}

// sourceAppPermissionsFromSettingsPatch converts sourceApps.rules from a
// settings patch, which is how version 1 backups carried permissions.
func sourceAppPermissionsFromSettingsPatch(patch map[string]any) []sourceapp.Permission {
	if len(patch) == 0 {
		return nil
	}
	clipboard, _ := patch["clipboard"].(map[string]any)
	sourceApps, _ := clipboard["sourceApps"].(map[string]any)
	rules, _ := sourceApps["rules"].([]any)
	out := make([]sourceapp.Permission, 0, len(rules))
	for _, value := range rules {
		rule, ok := value.(map[string]any)
		if !ok {
			continue
		}
		id, _ := rule["id"].(string)
		mode := sourceapp.Mode(stringValue(rule["mode"]))
		if id == "" || !sourceapp.IsMode(mode) {
			continue
		}
		out = append(out, sourceapp.Permission{AppID: id, Mode: mode, Origin: sourceapp.OriginUser})
	}
	return out
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

// legacySourceAppPermissions reads sourceApps.rules from settings.json as it
// was stored before the move. Unreadable or malformed files yield no rules;
// the settings store already falls back to defaults in that case.
func legacySourceAppPermissions(path string) []sourceapp.Permission {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return nil
	}
	var legacy struct {
		Clipboard struct {
			SourceApps struct {
				Rules []struct {
					ID   string `json:"id"`
					Mode string `json:"mode"`
				} `json:"rules"`
			} `json:"sourceApps"`
		} `json:"clipboard"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil
	}
	rules := legacy.Clipboard.SourceApps.Rules
	out := make([]sourceapp.Permission, 0, len(rules))
	for _, rule := range rules {
		mode := sourceapp.Mode(rule.Mode)
		if rule.ID == "" || !sourceapp.IsMode(mode) {
			continue
		}
		out = append(out, sourceapp.Permission{AppID: rule.ID, Mode: mode, Origin: sourceapp.OriginUser})
	}
	return out
}
