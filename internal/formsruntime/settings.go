package formsruntime

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
)

const settingsSingleton = "settings"

// MCPRedirectExceptions returns the owner-configured private-scheme OAuth
// callback exceptions for pocketcontext-core's dynamic MCP OAuth hook.
func MCPRedirectExceptions(app core.App) ([]string, error) {
	r, err := app.FindFirstRecordByFilter("forms_settings", "singleton = 'settings'")
	if err != nil {
		return nil, nil
	}
	uris := storedMCPRedirectExceptions(r)
	if len(uris) == 0 {
		return nil, nil
	}
	return appserver.ValidateOAuthRedirectExceptions(uris)
}

func storedMCPRedirectExceptions(r *core.Record) []string {
	if r == nil {
		return []string{}
	}
	raw := strings.TrimSpace(r.GetString("mcp_redirect_exceptions"))
	if raw == "" || raw == "null" {
		return []string{}
	}
	var uris []string
	if err := json.Unmarshal([]byte(raw), &uris); err != nil || uris == nil {
		return []string{}
	}
	return uris
}

func ensureSettingsRecord(app core.App) (*core.Record, error) {
	rec, err := app.FindFirstRecordByFilter("forms_settings", "singleton = 'settings'")
	if err == nil {
		return rec, nil
	}
	col, err := app.FindCollectionByNameOrId("forms_settings")
	if err != nil {
		return nil, err
	}
	rec = core.NewRecord(col)
	rec.Set("singleton", settingsSingleton)
	rec.Set("mcp_redirect_exceptions", []string{})
	rec.Set("revision", 1)
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func settingsToMap(rec *core.Record) map[string]any {
	return map[string]any{
		"id":                      rec.Id,
		"revision":                rec.GetInt("revision"),
		"mcp_redirect_exceptions": storedMCPRedirectExceptions(rec),
		"updated":                 rec.GetString("updated"),
	}
}

func readSettings(app core.App) (map[string]any, error) {
	rec, err := ensureSettingsRecord(app)
	if err != nil {
		return nil, err
	}
	return map[string]any{"settings": settingsToMap(rec)}, nil
}

func updateMCPRedirectExceptions(app core.App, input map[string]any, actor, reportedAgent string) (map[string]any, error) {
	raw, exists := input["mcp_redirect_exceptions"]
	if !exists {
		return nil, badReq("mcp_redirect_exceptions is required (array of exact private callback URIs)")
	}
	var uris []string
	if raw != nil {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return nil, badReq("mcp_redirect_exceptions must be an array of exact private callback URIs")
		}
		if err := json.Unmarshal(encoded, &uris); err != nil || uris == nil {
			return nil, badReq("mcp_redirect_exceptions must be an array of exact private callback URIs")
		}
	} else {
		uris = []string{}
	}
	valid, err := appserver.ValidateOAuthRedirectExceptions(uris)
	if err != nil {
		return nil, badReq(err.Error())
	}
	if valid == nil {
		valid = []string{}
	}

	rec, err := ensureSettingsRecord(app)
	if err != nil {
		return nil, err
	}
	if err := checkExpectedRevision(rec, input); err != nil {
		return nil, err
	}
	oldCount := len(storedMCPRedirectExceptions(rec))
	rec.Set("mcp_redirect_exceptions", valid)
	rec.Set("revision", rec.GetInt("revision")+1)
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	recordEvent(app, "", "mcp.redirect_exceptions.update", actor, reportedAgent, map[string]any{
		"old_count": oldCount,
		"new_count": len(valid),
	})
	return map[string]any{"settings": settingsToMap(rec)}, nil
}
