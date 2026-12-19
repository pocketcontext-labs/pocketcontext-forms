package formsruntime

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func init() {
	core.AppMigrations.Register(migrate1810000300FormsSchema, func(app core.App) error {
		return errors.New("Forms schema rollback requires a deliberate backup restore.")
	}, "1810000300_forms_schema.js")
	core.AppMigrations.Register(migrate1810000400FormsSettings, func(app core.App) error {
		return errors.New("Forms settings rollback requires a deliberate backup restore.")
	}, "1810000400_forms_settings.js")
	core.AppMigrations.Register(migrate1810000500FormsAntiSpam, func(app core.App) error {
		return errors.New("Forms anti-spam schema rollback requires a deliberate backup restore.")
	}, "1810000500_forms_antispam.js")
	core.AppMigrations.Register(migrate1810000600FormsWebhooks, func(app core.App) error {
		return errors.New("Forms webhooks rollback requires a deliberate backup restore.")
	}, "1810000600_forms_webhooks.js")
}

func strPtr(s string) *string { return &s }

func migrate1810000300FormsSchema(app core.App) error {
	signedIn := "@request.auth.id != '' && @request.auth.collectionName = 'users'"

	// 1. forms
	if _, err := app.FindCollectionByNameOrId("forms"); err != nil {
		c := core.NewBaseCollection("forms")
		c.ListRule = strPtr(signedIn)
		c.ViewRule = strPtr(signedIn)
		// Writes go through revision-checked custom routes (/api/forms/write, /api/forms/agent-write).
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "title", Required: true, Min: 1, Max: 120},
			&core.TextField{Name: "slug", Required: true, Min: 3, Max: 60},
			&core.TextField{Name: "status", Required: true, Max: 32},
			&core.TextField{Name: "theme", Required: true, Max: 32},
			&core.TextField{Name: "logo_asset_id", Max: 64},
			&core.TextField{Name: "settings_json", Max: 8192},
			&core.NumberField{Name: "revision", OnlyInt: true},
			&core.TextField{Name: "published_at", Max: 64},
			&core.TextField{Name: "archived_at", Max: 64},
			&core.TextField{Name: "notify_webhook_url", Hidden: true, Max: 2048},
			&core.TextField{Name: "notify_webhook_secret", Hidden: true, Max: 1024},
			&core.TextField{Name: "notify_webhook_format", Max: 32},
			&core.NumberField{Name: "webhook_last_status", OnlyInt: true},
			&core.TextField{Name: "webhook_last_error", Max: 512},
			&core.TextField{Name: "webhook_last_delivery_at", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_forms_slug_unique", true, "slug", "")
		c.AddIndex("idx_forms_status_updated", false, "status, updated", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	// 2. form_blocks
	if _, err := app.FindCollectionByNameOrId("form_blocks"); err != nil {
		c := core.NewBaseCollection("form_blocks")
		c.ListRule = strPtr(signedIn)
		c.ViewRule = strPtr(signedIn)
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "form_id", Required: true, Max: 64},
			&core.NumberField{Name: "position", OnlyInt: true},
			&core.TextField{Name: "type", Required: true, Max: 32},
			&core.TextField{Name: "title", Max: 300},
			&core.TextField{Name: "description", Max: 1000},
			&core.BoolField{Name: "required"},
			&core.TextField{Name: "image_asset_id", Max: 64},
			&core.TextField{Name: "options_json", Max: 32768},
			&core.TextField{Name: "archived_at", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_form_blocks_form_pos", false, "form_id, position", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	// 3. form_responses
	if _, err := app.FindCollectionByNameOrId("form_responses"); err != nil {
		c := core.NewBaseCollection("form_responses")
		c.ListRule = strPtr(signedIn)
		c.ViewRule = strPtr(signedIn)
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "form_id", Required: true, Max: 64},
			&core.TextField{Name: "token_hash", Required: true, Hidden: true, Max: 128},
			&core.TextField{Name: "status", Required: true, Max: 32},
			&core.TextField{Name: "answers_json", Max: 524288},
			&core.TextField{Name: "last_block_id", Max: 64},
			&core.TextField{Name: "started_at", Required: true, Max: 64},
			&core.TextField{Name: "completed_at", Max: 64},
			&core.TextField{Name: "archived_at", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_form_responses_form_started", false, "form_id, started_at", "")
		c.AddIndex("idx_form_responses_form_status", false, "form_id, status", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	// 4. form_assets
	if _, err := app.FindCollectionByNameOrId("form_assets"); err != nil {
		c := core.NewBaseCollection("form_assets")
		c.ListRule = strPtr(signedIn)
		c.ViewRule = strPtr(signedIn)
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "form_id", Required: true, Max: 64},
			&core.TextField{Name: "kind", Required: true, Max: 32},
			&core.TextField{Name: "sha256", Required: true, Max: 64},
			&core.TextField{Name: "storage_key", Required: true, Hidden: true, Max: 256},
			&core.TextField{Name: "mime_type", Required: true, Max: 64},
			&core.NumberField{Name: "size_bytes", OnlyInt: true},
			&core.TextField{Name: "archived_at", Max: 64},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_form_assets_form", false, "form_id", "")
		c.AddIndex("idx_form_assets_sha256", false, "sha256", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	// 5. form_events (append-only audit log)
	if _, err := app.FindCollectionByNameOrId("form_events"); err != nil {
		c := core.NewBaseCollection("form_events")
		c.ListRule = strPtr(signedIn)
		c.ViewRule = strPtr(signedIn)
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "form_id", Max: 64},
			&core.TextField{Name: "event_type", Required: true, Max: 64},
			&core.TextField{Name: "actor", Required: true, Max: 32},
			&core.TextField{Name: "reported_agent", Max: 120},
			&core.TextField{Name: "detail_json", Max: 16384},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		c.AddIndex("idx_form_events_form_created", false, "form_id, created", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	// 6. form_idempotency (internal, not exposed via SQL)
	if _, err := app.FindCollectionByNameOrId("form_idempotency"); err != nil {
		c := core.NewBaseCollection("form_idempotency")
		c.ListRule = nil
		c.ViewRule = nil
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "key", Required: true, Max: 160},
			&core.TextField{Name: "op", Required: true, Max: 64},
			&core.TextField{Name: "response_json", Max: 65536},
			&core.AutodateField{Name: "created", OnCreate: true},
		)
		c.AddIndex("idx_form_idempotency_key", true, "key", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	return nil
}

func migrate1810000400FormsSettings(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("forms_settings"); err != nil {
		c := core.NewBaseCollection("forms_settings")
		// Owner-managed internal workspace settings (never exposed via generic REST).
		c.ListRule = nil
		c.ViewRule = nil
		c.CreateRule = nil
		c.UpdateRule = nil
		c.DeleteRule = nil
		c.Fields.Add(
			&core.TextField{Name: "singleton", Required: true, Max: 32},
			&core.JSONField{Name: "mcp_redirect_exceptions", MaxSize: 65536},
			&core.NumberField{Name: "revision", OnlyInt: true},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		c.AddIndex("idx_forms_settings_singleton", true, "singleton", "")
		if err := app.Save(c); err != nil {
			return err
		}
	}

	col, err := app.FindCollectionByNameOrId("forms_settings")
	if err != nil {
		return err
	}
	if _, err := app.FindFirstRecordByFilter(col, "singleton = 'settings'"); err != nil {
		rec := core.NewRecord(col)
		rec.Set("singleton", "settings")
		rec.Set("mcp_redirect_exceptions", []string{})
		rec.Set("revision", 1)
		if err := app.Save(rec); err != nil {
			return err
		}
	}

	return nil
}

func migrate1810000500FormsAntiSpam(app core.App) error {
	if col, err := app.FindCollectionByNameOrId("forms_settings"); err == nil {
		changed := false
		if col.Fields.GetByName("challenge_secret") == nil {
			col.Fields.Add(&core.TextField{Name: "challenge_secret", Max: 128})
			changed = true
		}
		if changed {
			if err := app.Save(col); err != nil {
				return err
			}
		}
	}
	if col, err := app.FindCollectionByNameOrId("form_responses"); err == nil {
		changed := false
		if col.Fields.GetByName("spam_reason") == nil {
			col.Fields.Add(&core.TextField{Name: "spam_reason", Max: 64})
			changed = true
		}
		if col.Fields.GetByName("challenge_issued_ms") == nil {
			col.Fields.Add(&core.NumberField{Name: "challenge_issued_ms", OnlyInt: true})
			changed = true
		}
		if changed {
			if err := app.Save(col); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrate1810000600FormsWebhooks(app core.App) error {
	if col, err := app.FindCollectionByNameOrId("forms"); err == nil {
		changed := false
		if col.Fields.GetByName("notify_webhook_url") == nil {
			col.Fields.Add(&core.TextField{Name: "notify_webhook_url", Hidden: true, Max: 2048})
			changed = true
		}
		if col.Fields.GetByName("notify_webhook_secret") == nil {
			col.Fields.Add(&core.TextField{Name: "notify_webhook_secret", Hidden: true, Max: 1024})
			changed = true
		}
		if col.Fields.GetByName("notify_webhook_format") == nil {
			col.Fields.Add(&core.TextField{Name: "notify_webhook_format", Max: 32})
			changed = true
		}
		if col.Fields.GetByName("webhook_last_status") == nil {
			col.Fields.Add(&core.NumberField{Name: "webhook_last_status", OnlyInt: true})
			changed = true
		}
		if col.Fields.GetByName("webhook_last_error") == nil {
			col.Fields.Add(&core.TextField{Name: "webhook_last_error", Max: 512})
			changed = true
		}
		if col.Fields.GetByName("webhook_last_delivery_at") == nil {
			col.Fields.Add(&core.TextField{Name: "webhook_last_delivery_at", Max: 64})
			changed = true
		}
		if changed {
			if err := app.Save(col); err != nil {
				return err
			}
		}
	}
	return nil
}
