package formsruntime

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func runtimeCustomDomain() string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(os.Getenv("DROP_CUSTOM_DOMAIN")), "."))
}

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return e.Message }

func badReq(msg string) error   { return &apiError{Status: http.StatusBadRequest, Message: msg} }
func notFound(msg string) error { return &apiError{Status: http.StatusNotFound, Message: msg} }
func conflict(msg string) error { return &apiError{Status: http.StatusConflict, Message: msg} }
func forbidden(msg string) error { return &apiError{Status: http.StatusForbidden, Message: msg} }

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func recordEvent(app core.App, formID, eventType, actor, reportedAgent string, detail map[string]any) {
	col, err := app.FindCollectionByNameOrId("form_events")
	if err != nil {
		return
	}
	rec := core.NewRecord(col)
	rec.Set("form_id", formID)
	rec.Set("event_type", eventType)
	rec.Set("actor", actor)
	rec.Set("reported_agent", strings.TrimSpace(reportedAgent))
	if detail != nil {
		b, _ := json.Marshal(detail)
		rec.Set("detail_json", string(b))
	} else {
		rec.Set("detail_json", "{}")
	}
	_ = app.Save(rec)
}

func formToMap(rec *core.Record) map[string]any {
	logoID := rec.GetString("logo_asset_id")
	logoURL := ""
	if logoID != "" {
		logoURL = "/api/forms/asset/" + logoID
	}
	whFmt := strings.TrimSpace(rec.GetString("notify_webhook_format"))
	if whFmt == "" {
		whFmt = "auto"
	}
	return map[string]any{
		"id":                        rec.Id,
		"title":                     rec.GetString("title"),
		"slug":                      rec.GetString("slug"),
		"status":                    rec.GetString("status"),
		"theme":                     rec.GetString("theme"),
		"logo_asset_id":             logoID,
		"logo_url":                  logoURL,
		"settings":                  ParseFormSettings(rec.GetString("settings_json")),
		"webhook_configured":        strings.TrimSpace(rec.GetString("notify_webhook_url")) != "",
		"webhook_secret_configured": strings.TrimSpace(rec.GetString("notify_webhook_secret")) != "",
		"notify_webhook_format":     whFmt,
		"webhook_last_status":       rec.GetInt("webhook_last_status"),
		"webhook_last_error":        rec.GetString("webhook_last_error"),
		"webhook_last_delivery_at":  rec.GetString("webhook_last_delivery_at"),
		"revision":                  rec.GetInt("revision"),
		"published_at":              rec.GetString("published_at"),
		"archived_at":               rec.GetString("archived_at"),
		"created":                   rec.GetString("created"),
		"updated":                   rec.GetString("updated"),
	}
}

func blockToMap(rec *core.Record, publicSlug string) map[string]any {
	imgID := rec.GetString("image_asset_id")
	imgURL := ""
	if imgID != "" {
		if publicSlug != "" {
			imgURL = "/f/" + publicSlug + "/assets/" + imgID
		} else {
			imgURL = "/api/forms/asset/" + imgID
		}
	}
	out := map[string]any{
		"id":             rec.Id,
		"form_id":        rec.GetString("form_id"),
		"position":       rec.GetInt("position"),
		"type":           rec.GetString("type"),
		"title":          rec.GetString("title"),
		"description":    rec.GetString("description"),
		"required":       rec.GetBool("required"),
		"image_asset_id": imgID,
		"image_url":      imgURL,
		"options":        ParseBlockOptions(rec.GetString("options_json")),
	}
	if publicSlug == "" {
		out["archived_at"] = rec.GetString("archived_at")
		out["created"] = rec.GetString("created")
		out["updated"] = rec.GetString("updated")
	}
	return out
}

func responseToMap(rec *core.Record) map[string]any {
	answers := map[string]any{}
	if raw := rec.GetString("answers_json"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &answers)
	}
	return map[string]any{
		"id":            rec.Id,
		"form_id":       rec.GetString("form_id"),
		"status":        rec.GetString("status"),
		"spam_reason":   rec.GetString("spam_reason"),
		"answers":       answers,
		"last_block_id": rec.GetString("last_block_id"),
		"started_at":    rec.GetString("started_at"),
		"completed_at":  rec.GetString("completed_at"),
		"archived_at":   rec.GetString("archived_at"),
		"created":       rec.GetString("created"),
		"updated":       rec.GetString("updated"),
	}
}

func findActiveBlocks(app core.App, formID string) ([]*core.Record, error) {
	return app.FindRecordsByFilter(
		"form_blocks",
		"form_id = {:fid} && archived_at = ''",
		"+position,+created",
		MaxBlocksPerForm+10,
		0,
		dbx.Params{"fid": formID},
	)
}

func findPublishedFormBySlug(app core.App, slug string) (*core.Record, error) {
	return app.FindFirstRecordByFilter(
		"forms",
		"slug = {:slug} && status = 'published' && archived_at = ''",
		dbx.Params{"slug": slug},
	)
}

func computeFormStats(app core.App, formID string, blocks []*core.Record) map[string]any {
	resps, err := app.FindRecordsByFilter(
		"form_responses",
		"form_id = {:fid} && archived_at = ''",
		"-started_at",
		10000,
		0,
		dbx.Params{"fid": formID},
	)
	if err != nil {
		return map[string]any{"started": 0, "completed": 0, "unfinished": 0, "spam": 0, "completion_rate": 0}
	}
	started := 0
	completed := 0
	spam := 0
	dropoffCounts := map[string]int{}
	for _, r := range resps {
		st := r.GetString("status")
		if st == "spam" {
			spam++
			continue
		}
		started++
		if st == "completed" {
			completed++
		} else {
			if bid := r.GetString("last_block_id"); bid != "" {
				dropoffCounts[bid]++
			}
		}
	}
	unfinished := started - completed
	rate := 0
	if started > 0 {
		rate = (completed * 100) / started
	}
	topID, topTitle, topCount := "", "", 0
	blockTitles := map[string]string{}
	for _, b := range blocks {
		blockTitles[b.Id] = b.GetString("title")
	}
	for bid, c := range dropoffCounts {
		if c > topCount || (c == topCount && bid < topID) {
			topID, topCount = bid, c
			topTitle = blockTitles[bid]
		}
	}
	return map[string]any{
		"started":                 started,
		"completed":               completed,
		"unfinished":              unfinished,
		"spam":                    spam,
		"completion_rate":         rate,
		"top_dropoff_block_id":    topID,
		"top_dropoff_block_title": topTitle,
		"top_dropoff_count":       topCount,
	}
}

func handleRead(app core.App, op string, input map[string]any) (any, error) {
	return handleReadCtx(context.Background(), app, op, input)
}

func handleReadCtx(ctx context.Context, app core.App, op string, input map[string]any) (any, error) {
	switch op {
	case "custom_domain.get":
		return map[string]any{
			"hostname":    runtimeCustomDomain(),
			"manage_url":  strings.TrimSpace(os.Getenv("DROP_APP_MANAGE_URL")),
			"support_url": strings.TrimSpace(os.Getenv("DROP_APP_SUPPORT_URL")),
		}, nil

	case "dashboard":
		includeArchived, _ := input["include_archived"].(bool)
		filter := "archived_at = ''"
		if includeArchived {
			filter = ""
		}
		forms, err := app.FindRecordsByFilter("forms", filter, "-updated", MaxFormsPerSpace, 0)
		if err != nil {
			return nil, err
		}
		resps, _ := app.FindRecordsByFilter("form_responses", "archived_at = ''", "", 50000, 0)
		type counts struct{ started, completed, spam int }
		byForm := map[string]*counts{}
		for _, r := range resps {
			fid := r.GetString("form_id")
			c := byForm[fid]
			if c == nil {
				c = &counts{}
				byForm[fid] = c
			}
			st := r.GetString("status")
			if st == "spam" {
				c.spam++
				continue
			}
			c.started++
			if st == "completed" {
				c.completed++
			}
		}
		activeFormsCount, totalPublished, totalStarted, totalCompleted, totalSpam := 0, 0, 0, 0, 0
		items := make([]map[string]any, 0, len(forms))
		for _, f := range forms {
			active := f.GetString("archived_at") == ""
			if active {
				activeFormsCount++
				if f.GetString("status") == "published" {
					totalPublished++
				}
			}
			c := byForm[f.Id]
			s, comp, sp := 0, 0, 0
			if c != nil {
				s, comp, sp = c.started, c.completed, c.spam
			}
			if active {
				totalStarted += s
				totalCompleted += comp
				totalSpam += sp
			}
			rate := 0
			if s > 0 {
				rate = (comp * 100) / s
			}
			m := formToMap(f)
			m["started_count"] = s
			m["completed_count"] = comp
			m["unfinished_count"] = s - comp
			m["spam_count"] = sp
			m["completion_rate"] = rate
			items = append(items, m)
		}
		overallRate := 0
		if totalStarted > 0 {
			overallRate = (totalCompleted * 100) / totalStarted
		}
		return map[string]any{
			"summary": map[string]any{
				"forms_count":      activeFormsCount,
				"published_count":  totalPublished,
				"started_count":    totalStarted,
				"completed_count":  totalCompleted,
				"unfinished_count": totalStarted - totalCompleted,
				"spam_count":       totalSpam,
				"completion_rate":  overallRate,
			},
			"forms":         items,
			"custom_domain": runtimeCustomDomain(),
		}, nil

	case "form.get":
		var form *core.Record
		var err error
		if fid, _ := input["form_id"].(string); strings.TrimSpace(fid) != "" {
			form, err = app.FindRecordById("forms", strings.TrimSpace(fid))
		} else if slug, _ := input["slug"].(string); strings.TrimSpace(slug) != "" {
			form, err = app.FindFirstRecordByFilter("forms", "slug = {:slug}", dbx.Params{"slug": strings.TrimSpace(slug)})
		} else {
			return nil, badReq("form_id or slug is required")
		}
		if err != nil {
			return nil, notFound("Form not found.")
		}
		blocks, err := findActiveBlocks(app, form.Id)
		if err != nil {
			return nil, err
		}
		blockMaps := make([]map[string]any, 0, len(blocks))
		for _, b := range blocks {
			blockMaps = append(blockMaps, blockToMap(b, ""))
		}
		events, _ := app.FindRecordsByFilter("form_events", "form_id = {:fid}", "-created", 20, 0, dbx.Params{"fid": form.Id})
		eventMaps := make([]map[string]any, 0, len(events))
		for _, ev := range events {
			var detail map[string]any
			_ = json.Unmarshal([]byte(ev.GetString("detail_json")), &detail)
			eventMaps = append(eventMaps, map[string]any{
				"id":             ev.Id,
				"event_type":     ev.GetString("event_type"),
				"actor":          ev.GetString("actor"),
				"reported_agent": ev.GetString("reported_agent"),
				"detail":         detail,
				"created":        ev.GetString("created"),
			})
		}
		return map[string]any{
			"form":          formToMap(form),
			"blocks":        blockMaps,
			"stats":         computeFormStats(app, form.Id, blocks),
			"recent_events": eventMaps,
		}, nil

	case "responses.list":
		fid := strings.TrimSpace(strVal(input["form_id"]))
		includeUnfinished, _ := input["include_unfinished"].(bool)
		statusFilter := strings.ToLower(strings.TrimSpace(strVal(input["status"])))
		if statusFilter != "" && statusFilter != "all" && statusFilter != "completed" && statusFilter != "started" && statusFilter != "spam" {
			return nil, badReq(`status must be "all", "completed", "started", or "spam"`)
		}
		fromDate := strings.TrimSpace(strVal(input["from"]))
		toDate := strings.TrimSpace(strVal(input["to"]))
		search := strings.ToLower(strings.TrimSpace(strVal(input["search"])))
		limit := intVal(input["limit"], 50)
		if limit < 1 {
			limit = 50
		}
		if limit > 200 {
			limit = 200
		}
		offset := intVal(input["offset"], 0)
		if offset < 0 {
			offset = 0
		}

		formMap := map[string]*core.Record{}
		blocksByForm := map[string][]*core.Record{}
		var stats map[string]any

		filter := "archived_at = ''"
		params := dbx.Params{}

		includeArchivedForms, _ := input["include_archived_forms"].(bool)
		if fid != "" {
			form, err := app.FindRecordById("forms", fid)
			if err != nil {
				return nil, notFound("Form not found.")
			}
			formMap[form.Id] = form
			blocks, _ := findActiveBlocks(app, form.Id)
			blocksByForm[form.Id] = blocks
			stats = computeFormStats(app, form.Id, blocks)
			filter = "form_id = {:fid} && archived_at = ''"
			params["fid"] = form.Id
		} else {
			formFilter := "archived_at = ''"
			if includeArchivedForms {
				formFilter = ""
			}
			allForms, _ := app.FindRecordsByFilter("forms", formFilter, "", MaxFormsPerSpace+10, 0)
			for _, f := range allForms {
				formMap[f.Id] = f
			}
			allBlocks, _ := app.FindRecordsByFilter("form_blocks", "archived_at = ''", "+position,+created", 20000, 0)
			for _, b := range allBlocks {
				bfid := b.GetString("form_id")
				blocksByForm[bfid] = append(blocksByForm[bfid], b)
			}
		}

		// Compute scope stats across all non-archived responses (excluding archived forms unless explicitly requested)
		rawScope, err := app.FindRecordsByFilter("form_responses", filter, "-started_at", 10000, 0, params)
		if err != nil {
			return nil, err
		}
		scopeAll := make([]*core.Record, 0, len(rawScope))
		for _, r := range rawScope {
			if fid == "" && !includeArchivedForms && formMap[r.GetString("form_id")] == nil {
				continue
			}
			scopeAll = append(scopeAll, r)
		}
		if stats == nil {
			started := 0
			completed := 0
			spam := 0
			for _, r := range scopeAll {
				st := r.GetString("status")
				if st == "spam" {
					spam++
					continue
				}
				started++
				if st == "completed" {
					completed++
				}
			}
			rate := 0
			if started > 0 {
				rate = (completed * 100) / started
			}
			stats = map[string]any{
				"started":         started,
				"completed":       completed,
				"unfinished":      started - completed,
				"spam":            spam,
				"completion_rate": rate,
			}
		}

		filtered := make([]*core.Record, 0, len(scopeAll))
		for _, r := range scopeAll {
			rStatus := r.GetString("status")
			if statusFilter == "spam" {
				if rStatus != "spam" {
					continue
				}
			} else if rStatus == "spam" {
				continue
			} else if statusFilter == "completed" {
				if rStatus != "completed" {
					continue
				}
			} else if statusFilter == "started" {
				if rStatus == "completed" {
					continue
				}
			} else if statusFilter == "" && !includeUnfinished {
				if rStatus != "completed" {
					continue
				}
			}
			startedDay := r.GetString("started_at")
			if len(startedDay) >= 10 {
				startedDay = startedDay[:10]
			}
			if fromDate != "" && startedDay < fromDate {
				continue
			}
			if toDate != "" && startedDay > toDate {
				continue
			}
			if search != "" {
				f := formMap[r.GetString("form_id")]
				fTitle, fSlug := "", ""
				if f != nil {
					fTitle = f.GetString("title")
					fSlug = f.GetString("slug")
				}
				hay := strings.ToLower(r.GetString("answers_json") + " " + r.Id + " " + rStatus + " " + fTitle + " " + fSlug)
				if !strings.Contains(hay, search) {
					continue
				}
			}
			filtered = append(filtered, r)
		}

		total := len(filtered)
		end := offset + limit
		if offset > total {
			offset = total
		}
		if end > total {
			end = total
		}
		page := make([]map[string]any, 0, end-offset)
		for _, r := range filtered[offset:end] {
			item := responseToMap(r)
			rfid := r.GetString("form_id")
			if f := formMap[rfid]; f != nil {
				item["form_title"] = f.GetString("title")
				item["form_slug"] = f.GetString("slug")
			} else {
				item["form_title"] = ""
				item["form_slug"] = ""
			}
			ansMap, _ := item["answers"].(map[string]any)
			fields := make([]map[string]any, 0)
			for _, b := range blocksByForm[rfid] {
				if !IsQuestionBlock(b.GetString("type")) {
					continue
				}
				val, has := ansMap[b.Id]
				if !has || val == nil || val == "" {
					continue
				}
				fields = append(fields, map[string]any{
					"block_id": b.Id,
					"title":    b.GetString("title"),
					"type":     b.GetString("type"),
					"value":    val,
				})
			}
			item["fields"] = fields
			page = append(page, item)
		}
		return map[string]any{
			"responses": page,
			"total":     total,
			"limit":     limit,
			"offset":    offset,
			"stats":     stats,
		}, nil

	case "response.get":
		rid := strings.TrimSpace(strVal(input["response_id"]))
		if rid == "" {
			return nil, badReq("response_id is required")
		}
		rec, err := app.FindRecordById("form_responses", rid)
		if err != nil {
			return nil, notFound("Response not found.")
		}
		return map[string]any{"response": responseToMap(rec)}, nil

	case "events.list":
		fid := strings.TrimSpace(strVal(input["form_id"]))
		limit := intVal(input["limit"], 50)
		if limit < 1 || limit > 200 {
			limit = 50
		}
		filter := ""
		params := dbx.Params{}
		if fid != "" {
			filter = "form_id = {:fid}"
			params["fid"] = fid
		}
		events, err := app.FindRecordsByFilter("form_events", filter, "-created", limit, 0, params)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(events))
		for _, ev := range events {
			var detail map[string]any
			_ = json.Unmarshal([]byte(ev.GetString("detail_json")), &detail)
			out = append(out, map[string]any{
				"id":             ev.Id,
				"form_id":        ev.GetString("form_id"),
				"event_type":     ev.GetString("event_type"),
				"actor":          ev.GetString("actor"),
				"reported_agent": ev.GetString("reported_agent"),
				"detail":         detail,
				"created":        ev.GetString("created"),
			})
		}
		return map[string]any{"events": out}, nil

	case "settings.get":
		return readSettings(app)

	default:
		return nil, badReq(fmt.Sprintf("unknown read operation %q", op))
	}
}

// ownerOnlyOps lists operations blocked on /api/forms/agent-write (403 before idempotency replay).
// Note: form.publish and form.unpublish are explicitly ALLOWED for agents per locked product spec.
var ownerOnlyOps = map[string]bool{
	"webhook.credentials.update":     true,
	"mcp.redirect_exceptions.update": true,
}

func handleWrite(app core.App, op string, input map[string]any, actor, reportedAgent, idempotencyKey string) (any, error) {
	return handleWriteCtx(context.Background(), app, op, input, actor, reportedAgent, idempotencyKey)
}

func handleWriteCtx(ctx context.Context, app core.App, op string, input map[string]any, actor, reportedAgent, idempotencyKey string) (any, error) {
	if actor == "agent" && ownerOnlyOps[op] {
		return nil, forbidden("This operation is restricted to the owner browser.")
	}
	if idempotencyKey = strings.TrimSpace(idempotencyKey); idempotencyKey != "" {
		if len(idempotencyKey) > 160 {
			return nil, badReq("idempotency_key is too long")
		}
		if existing, err := app.FindFirstRecordByFilter("form_idempotency", "key = {:k}", dbx.Params{"k": idempotencyKey}); err == nil {
			if existing.GetString("op") != op {
				return nil, conflict("idempotency_key was already used for a different operation")
			}
			raw := strings.TrimSpace(existing.GetString("response_json"))
			if raw != "" {
				return json.RawMessage(raw), nil
			}
		}
	}

	if op == "form.test_alert" {
		return handleFormTestAlert(app, input)
	}

	var result any
	err := app.RunInTransaction(func(tx core.App) error {
		var txErr error
		result, txErr = execWriteOp(tx, op, input, actor, reportedAgent)
		if txErr != nil {
			return txErr
		}
		if idempotencyKey != "" {
			if col, err := tx.FindCollectionByNameOrId("form_idempotency"); err == nil {
				rec := core.NewRecord(col)
				rec.Set("key", idempotencyKey)
				rec.Set("op", op)
				b, _ := json.Marshal(result)
				rec.Set("response_json", string(b))
				_ = tx.Save(rec)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func checkExpectedRevision(form *core.Record, input map[string]any) error {
	raw, exists := input["expected_revision"]
	if !exists || raw == nil {
		return nil
	}
	expected := intVal(raw, -1)
	if expected < 0 || form.GetInt("revision") != expected {
		return conflict(fmt.Sprintf("revision mismatch: expected %d, current %d", expected, form.GetInt("revision")))
	}
	return nil
}

func bumpRevision(app core.App, form *core.Record) error {
	form.Set("revision", form.GetInt("revision")+1)
	return app.Save(form)
}

func execWriteOp(app core.App, op string, input map[string]any, actor, reportedAgent string) (any, error) {
	switch op {
	case "mcp.redirect_exceptions.update":
		return updateMCPRedirectExceptions(app, input, actor, reportedAgent)

	case "form.create":
		existing, _ := app.FindRecordsByFilter("forms", "archived_at = ''", "", MaxFormsPerSpace+1, 0)
		if len(existing) >= MaxFormsPerSpace {
			return nil, badReq(fmt.Sprintf("maximum of %d active forms reached", MaxFormsPerSpace))
		}
		title := strings.TrimSpace(strVal(input["title"]))
		if title == "" {
			title = "Untitled form"
		}
		if utf8.RuneCountInString(title) > MaxTitleLen {
			return nil, badReq("title must be 1 to 120 characters")
		}
		slug := strings.TrimSpace(strings.ToLower(strVal(input["slug"])))
		if slug == "" {
			slug = GenerateSlug(title)
		} else if err := ValidateSlug(slug); err != nil {
			return nil, badReq(err.Error())
		}
		if _, err := app.FindFirstRecordByFilter("forms", "slug = {:s}", dbx.Params{"s": slug}); err == nil {
			return nil, conflict("a form with that slug already exists")
		}
		theme := strings.TrimSpace(strings.ToLower(strVal(input["theme"])))
		if theme == "" {
			theme = "paper"
		}
		if err := ValidateTheme(theme); err != nil {
			return nil, badReq(err.Error())
		}
		settings := DefaultFormSettings()
		if sMap, ok := input["settings"].(map[string]any); ok {
			if err := applyFormSettingsPatch(&settings, sMap); err != nil {
				return nil, err
			}
		}
		settingsBytes, _ := json.Marshal(settings)

		formsCol, err := app.FindCollectionByNameOrId("forms")
		if err != nil {
			return nil, err
		}
		form := core.NewRecord(formsCol)
		form.Set("title", title)
		form.Set("slug", slug)
		form.Set("status", "draft")
		form.Set("theme", theme)
		form.Set("settings_json", string(settingsBytes))
		form.Set("revision", 1)
		if err := app.Save(form); err != nil {
			return nil, err
		}

		blocksCol, err := app.FindCollectionByNameOrId("form_blocks")
		if err != nil {
			return nil, err
		}

		// Create caller-specified blocks or default 3 starter screens.
		var rawBlocks []any
		if b, ok := input["blocks"].([]any); ok && len(b) > 0 {
			rawBlocks = b
		}
		createdBlocks := make([]map[string]any, 0)
		if len(rawBlocks) > 0 {
			if len(rawBlocks) > MaxBlocksPerForm {
				return nil, badReq(fmt.Sprintf("at most %d blocks per form", MaxBlocksPerForm))
			}
			hasWelcome, hasEnd := false, false
			for i, item := range rawBlocks {
				bm, ok := item.(map[string]any)
				if !ok {
					return nil, badReq("each block must be an object")
				}
				rec, err := buildBlockRecord(blocksCol, form.Id, i, bm, &hasWelcome, &hasEnd)
				if err != nil {
					return nil, err
				}
				if err := app.Save(rec); err != nil {
					return nil, err
				}
				createdBlocks = append(createdBlocks, blockToMap(rec, ""))
			}
		} else {
			starters := []map[string]any{
				{"type": "welcome", "title": "Welcome", "description": "Take a moment to share your answers.", "options": map[string]any{"buttonLabel": "Start"}},
				{"type": "short_text", "title": "What is your name?", "required": true, "options": map[string]any{"placeholder": "Type your answer...", "maxLength": 120}},
				{"type": "end", "title": "Thank you!", "description": "Your response has been recorded."},
			}
			hasWelcome, hasEnd := false, false
			for i, bm := range starters {
				rec, err := buildBlockRecord(blocksCol, form.Id, i, bm, &hasWelcome, &hasEnd)
				if err != nil {
					return nil, err
				}
				if err := app.Save(rec); err != nil {
					return nil, err
				}
				createdBlocks = append(createdBlocks, blockToMap(rec, ""))
			}
		}

		recordEvent(app, form.Id, "form.created", actor, reportedAgent, map[string]any{"slug": slug, "title": title})
		return map[string]any{"form": formToMap(form), "blocks": createdBlocks}, nil

	case "form.update":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		if v, ok := input["title"].(string); ok {
			t := strings.TrimSpace(v)
			if t == "" || utf8.RuneCountInString(t) > MaxTitleLen {
				return nil, badReq("title must be 1 to 120 characters")
			}
			form.Set("title", t)
		}
		if v, ok := input["slug"].(string); ok {
			s := strings.TrimSpace(strings.ToLower(v))
			if err := ValidateSlug(s); err != nil {
				return nil, badReq(err.Error())
			}
			if s != form.GetString("slug") {
				if _, err := app.FindFirstRecordByFilter("forms", "slug = {:s} && id != {:id}", dbx.Params{"s": s, "id": form.Id}); err == nil {
					return nil, conflict("that slug is already in use")
				}
				form.Set("slug", s)
			}
		}
		if v, ok := input["theme"].(string); ok {
			th := strings.TrimSpace(strings.ToLower(v))
			if err := ValidateTheme(th); err != nil {
				return nil, badReq(err.Error())
			}
			form.Set("theme", th)
		}
		if v, exists := input["logo_asset_id"]; exists {
			aid := strings.TrimSpace(strVal(v))
			if aid != "" {
				if _, err := app.FindFirstRecordByFilter("form_assets", "id = {:id} && form_id = {:fid} && archived_at = ''", dbx.Params{"id": aid, "fid": form.Id}); err != nil {
					return nil, badReq("logo_asset_id not found on this form")
				}
			}
			form.Set("logo_asset_id", aid)
		}
		if sMap, ok := input["settings"].(map[string]any); ok {
			cur := ParseFormSettings(form.GetString("settings_json"))
			if err := applyFormSettingsPatch(&cur, sMap); err != nil {
				return nil, err
			}
			b, _ := json.Marshal(cur)
			form.Set("settings_json", string(b))
		}
		if rawWH, hasWH := input["notify_webhook_url"]; hasWH {
			wh := strings.TrimSpace(strVal(rawWH))
			if wh != "" {
				if err := validatePublicWebhookURL(wh); err != nil {
					return nil, badReq(err.Error())
				}
			} else {
				form.Set("webhook_last_status", 0)
				form.Set("webhook_last_error", "")
				form.Set("webhook_last_delivery_at", "")
			}
			form.Set("notify_webhook_url", wh)
		}
		if rawSec, hasSec := input["notify_webhook_secret"]; hasSec {
			sec := strings.TrimSpace(strVal(rawSec))
			if sec != "" {
				if err := validateWebhookSecret(sec); err != nil {
					return nil, badReq(err.Error())
				}
			}
			form.Set("notify_webhook_secret", sec)
		}
		if v, ok := input["notify_webhook_format"].(string); ok && strings.TrimSpace(v) != "" {
			fmtVal := strings.ToLower(strings.TrimSpace(v))
			switch fmtVal {
			case "auto", "generic", "slack", "discord", "ntfy":
				form.Set("notify_webhook_format", fmtVal)
			default:
				return nil, badReq("Unsupported notify_webhook_format.")
			}
		}
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "form.updated", actor, reportedAgent, map[string]any{"slug": form.GetString("slug"), "title": form.GetString("title")})
		return map[string]any{"form": formToMap(form)}, nil

	case "form.publish":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		if err := ValidateSlug(form.GetString("slug")); err != nil {
			return nil, badReq("invalid form slug: " + err.Error())
		}
		if err := ValidateTheme(form.GetString("theme")); err != nil {
			return nil, badReq("invalid form theme: " + err.Error())
		}
		blocks, err := findActiveBlocks(app, form.Id)
		if err != nil || len(blocks) == 0 {
			return nil, badReq("add at least one block before publishing")
		}
		form.Set("status", "published")
		form.Set("published_at", nowUTC())
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "form.published", actor, reportedAgent, map[string]any{"slug": form.GetString("slug")})
		return map[string]any{"form": formToMap(form), "public_path": "/f/" + form.GetString("slug")}, nil

	case "form.unpublish":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		form.Set("status", "draft")
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "form.unpublished", actor, reportedAgent, map[string]any{"slug": form.GetString("slug")})
		return map[string]any{"form": formToMap(form)}, nil

	case "form.archive":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		form.Set("status", "archived")
		form.Set("archived_at", nowUTC())
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "form.archived", actor, reportedAgent, map[string]any{"slug": form.GetString("slug")})
		return map[string]any{"form": formToMap(form)}, nil

	case "form.restore":
		fid := strings.TrimSpace(strVal(input["form_id"]))
		if fid == "" {
			return nil, badReq("form_id is required")
		}
		form, err := app.FindRecordById("forms", fid)
		if err != nil {
			return nil, notFound("Form not found.")
		}
		form.Set("archived_at", "")
		form.Set("status", "draft")
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "form.restored", actor, reportedAgent, nil)
		return map[string]any{"form": formToMap(form)}, nil

	case "block.create":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		blocks, err := findActiveBlocks(app, form.Id)
		if err != nil {
			return nil, err
		}
		if len(blocks) >= MaxBlocksPerForm {
			return nil, badReq(fmt.Sprintf("at most %d blocks per form", MaxBlocksPerForm))
		}
		hasWelcome, hasEnd := false, false
		for _, b := range blocks {
			if b.GetString("type") == "welcome" {
				hasWelcome = true
			}
			if b.GetString("type") == "end" {
				hasEnd = true
			}
		}
		pos := len(blocks)
		if rawPos, ok := input["position"]; ok && rawPos != nil {
			pos = intVal(rawPos, len(blocks))
			if pos < 0 {
				pos = 0
			}
			if pos > len(blocks) {
				pos = len(blocks)
			}
		} else if strVal(input["type"]) == "welcome" {
			pos = 0
		} else if hasEnd && strVal(input["type"]) != "end" {
			// Insert new questions just before the End screen by default.
			pos = len(blocks) - 1
		}
		blocksCol, err := app.FindCollectionByNameOrId("form_blocks")
		if err != nil {
			return nil, err
		}
		rec, err := buildBlockRecord(blocksCol, form.Id, pos, input, &hasWelcome, &hasEnd)
		if err != nil {
			return nil, err
		}
		// Shift existing blocks at >= pos
		for _, b := range blocks {
			p := b.GetInt("position")
			if p >= pos {
				b.Set("position", p+1)
				if err := app.Save(b); err != nil {
					return nil, err
				}
			}
		}
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		if err := normalizeBlockPositions(app, form.Id); err != nil {
			return nil, err
		}
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "block.created", actor, reportedAgent, map[string]any{"block_id": rec.Id, "type": rec.GetString("type")})
		updatedBlocks, _ := findActiveBlocks(app, form.Id)
		return map[string]any{"block": blockToMap(rec, ""), "blocks": blocksToMaps(updatedBlocks), "form": formToMap(form)}, nil

	case "block.update":
		bid := strings.TrimSpace(strVal(input["block_id"]))
		if bid == "" {
			return nil, badReq("block_id is required")
		}
		rec, err := app.FindRecordById("form_blocks", bid)
		if err != nil || rec.GetString("archived_at") != "" {
			return nil, notFound("Block not found.")
		}
		form, err := app.FindRecordById("forms", rec.GetString("form_id"))
		if err != nil || form.GetString("archived_at") != "" {
			return nil, notFound("Form not found.")
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		if v, ok := input["title"].(string); ok {
			if utf8.RuneCountInString(v) > MaxBlockTitleLen {
				return nil, badReq("block title exceeds 300 characters")
			}
			rec.Set("title", v)
		}
		if v, ok := input["description"].(string); ok {
			if utf8.RuneCountInString(v) > MaxBlockDescLen {
				return nil, badReq("block description exceeds 1000 characters")
			}
			rec.Set("description", v)
		}
		if v, ok := input["required"].(bool); ok && IsQuestionBlock(rec.GetString("type")) {
			rec.Set("required", v)
		}
		if v, exists := input["image_asset_id"]; exists {
			aid := strings.TrimSpace(strVal(v))
			if aid != "" {
				if _, err := app.FindFirstRecordByFilter("form_assets", "id = {:id} && form_id = {:fid} && archived_at = ''", dbx.Params{"id": aid, "fid": form.Id}); err != nil {
					return nil, badReq("image_asset_id not found on this form")
				}
			}
			rec.Set("image_asset_id", aid)
		}
		if rawOpts, ok := input["options"].(map[string]any); ok {
			cur := ParseBlockOptions(rec.GetString("options_json"))
			merged, err := mergeBlockOptions(rec.GetString("type"), cur, rawOpts)
			if err != nil {
				return nil, badReq(err.Error())
			}
			b, _ := json.Marshal(merged)
			rec.Set("options_json", string(b))
		}
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		return map[string]any{"block": blockToMap(rec, ""), "form": formToMap(form)}, nil

	case "block.reorder":
		form, err := loadActiveForm(app, input)
		if err != nil {
			return nil, err
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		rawIDs, ok := input["block_ids"].([]any)
		if !ok || len(rawIDs) == 0 {
			return nil, badReq("block_ids array is required")
		}
		blocks, err := findActiveBlocks(app, form.Id)
		if err != nil {
			return nil, err
		}
		if len(rawIDs) != len(blocks) {
			return nil, badReq("block_ids must contain every active block on this form")
		}
		byID := map[string]*core.Record{}
		for _, b := range blocks {
			byID[b.Id] = b
		}
		seen := map[string]bool{}
		for idx, item := range rawIDs {
			id := strings.TrimSpace(strVal(item))
			b, ok := byID[id]
			if !ok || seen[id] {
				return nil, badReq("invalid or duplicate block_id in block_ids")
			}
			seen[id] = true
			b.Set("position", idx)
			if err := app.Save(b); err != nil {
				return nil, err
			}
		}
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "block.reordered", actor, reportedAgent, nil)
		updatedBlocks, _ := findActiveBlocks(app, form.Id)
		return map[string]any{"blocks": blocksToMaps(updatedBlocks), "form": formToMap(form)}, nil

	case "block.archive":
		bid := strings.TrimSpace(strVal(input["block_id"]))
		if bid == "" {
			return nil, badReq("block_id is required")
		}
		rec, err := app.FindRecordById("form_blocks", bid)
		if err != nil || rec.GetString("archived_at") != "" {
			return nil, notFound("Block not found.")
		}
		form, err := app.FindRecordById("forms", rec.GetString("form_id"))
		if err != nil || form.GetString("archived_at") != "" {
			return nil, notFound("Form not found.")
		}
		if err := checkExpectedRevision(form, input); err != nil {
			return nil, err
		}
		rec.Set("archived_at", nowUTC())
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		if err := normalizeBlockPositions(app, form.Id); err != nil {
			return nil, err
		}
		if err := bumpRevision(app, form); err != nil {
			return nil, err
		}
		recordEvent(app, form.Id, "block.archived", actor, reportedAgent, map[string]any{"block_id": rec.Id})
		updatedBlocks, _ := findActiveBlocks(app, form.Id)
		return map[string]any{"blocks": blocksToMaps(updatedBlocks), "form": formToMap(form)}, nil

	case "response.archive":
		rid := strings.TrimSpace(strVal(input["response_id"]))
		if rid == "" {
			return nil, badReq("response_id is required")
		}
		rec, err := app.FindRecordById("form_responses", rid)
		if err != nil {
			return nil, notFound("Response not found.")
		}
		rec.Set("archived_at", nowUTC())
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		recordEvent(app, rec.GetString("form_id"), "response.archived", actor, reportedAgent, map[string]any{"response_id": rec.Id})
		return map[string]any{"response": responseToMap(rec)}, nil

	case "response.restore":
		rid := strings.TrimSpace(strVal(input["response_id"]))
		if rid == "" {
			return nil, badReq("response_id is required")
		}
		rec, err := app.FindRecordById("form_responses", rid)
		if err != nil {
			return nil, notFound("Response not found.")
		}
		rec.Set("archived_at", "")
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		recordEvent(app, rec.GetString("form_id"), "response.restored", actor, reportedAgent, map[string]any{"response_id": rec.Id})
		return map[string]any{"response": responseToMap(rec)}, nil

	case "response.mark_spam":
		rid := strings.TrimSpace(strVal(input["response_id"]))
		if rid == "" {
			return nil, badReq("response_id is required")
		}
		rec, err := app.FindRecordById("form_responses", rid)
		if err != nil {
			return nil, notFound("Response not found.")
		}
		reason := strings.TrimSpace(strVal(input["spam_reason"]))
		if reason == "" {
			reason = "manual"
		}
		if len(reason) > 64 {
			reason = reason[:64]
		}
		rec.Set("status", "spam")
		rec.Set("spam_reason", reason)
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		recordEvent(app, rec.GetString("form_id"), "response.marked_spam", actor, reportedAgent, map[string]any{"response_id": rec.Id, "spam_reason": reason})
		return map[string]any{"response": responseToMap(rec)}, nil

	case "response.unmark_spam":
		rid := strings.TrimSpace(strVal(input["response_id"]))
		if rid == "" {
			return nil, badReq("response_id is required")
		}
		rec, err := app.FindRecordById("form_responses", rid)
		if err != nil {
			return nil, notFound("Response not found.")
		}
		nextStatus := "started"
		if strings.TrimSpace(rec.GetString("completed_at")) != "" {
			nextStatus = "completed"
		}
		rec.Set("status", nextStatus)
		rec.Set("spam_reason", "")
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		recordEvent(app, rec.GetString("form_id"), "response.unmarked_spam", actor, reportedAgent, map[string]any{"response_id": rec.Id})
		return map[string]any{"response": responseToMap(rec)}, nil

	default:
		return nil, badReq(fmt.Sprintf("unknown write operation %q", op))
	}
}

func handleFormTestAlert(app core.App, input map[string]any) (any, error) {
	form, err := loadActiveForm(app, input)
	if err != nil {
		return nil, err
	}
	whURL := strings.TrimSpace(form.GetString("notify_webhook_url"))
	if whURL == "" {
		return nil, badReq("No webhook URL is configured on this form.")
	}
	whSecret := strings.TrimSpace(form.GetString("notify_webhook_secret"))
	whFmt := strings.TrimSpace(form.GetString("notify_webhook_format"))
	blocks, _ := findActiveBlocks(app, form.Id)

	sampleAnswers := map[string]any{}
	for _, blk := range blocks {
		bt := blk.GetString("type")
		if !IsQuestionBlock(bt) {
			continue
		}
		opts := ParseBlockOptions(blk.GetString("options_json"))
		switch bt {
		case "email":
			sampleAnswers[blk.Id] = "ada@example.com"
		case "number":
			sampleAnswers[blk.Id] = 25
		case "date":
			sampleAnswers[blk.Id] = "2026-12-18"
		case "yes_no":
			sampleAnswers[blk.Id] = true
		case "multiple_choice", "dropdown":
			if len(opts.Choices) > 0 {
				sampleAnswers[blk.Id] = opts.Choices[0]
			} else {
				sampleAnswers[blk.Id] = "Option A"
			}
		case "checkboxes":
			if len(opts.Choices) > 0 {
				sampleAnswers[blk.Id] = []string{opts.Choices[0]}
			} else {
				sampleAnswers[blk.Id] = []string{"Option A"}
			}
		default:
			titleLower := strings.ToLower(blk.GetString("title"))
			switch {
			case strings.Contains(titleLower, "name"):
				sampleAnswers[blk.Id] = "Ada Lovelace"
			case strings.Contains(titleLower, "company") || strings.Contains(titleLower, "org"):
				sampleAnswers[blk.Id] = "Analytical Engines"
			default:
				sampleAnswers[blk.Id] = "Test response from PocketContext Forms"
			}
		}
	}
	now := nowUTC()
	testPayload := buildWebhookResponsePayload("test", "completed", now, now, sampleAnswers, blocks)
	if len(testPayload.Payload) == 0 {
		testPayload.Payload = map[string]any{
			"name":       "Ada Lovelace",
			"email":      "ada@example.com",
			"company":    "Analytical Engines",
			"seat_count": 25,
			"message":    "This is a test webhook from PocketContext Forms.",
		}
	}
	status, err := sendFormResponseWebhook(whURL, whFmt, whSecret, form.Id, form.GetString("slug"), form.GetString("title"), testPayload, true)
	recordFormWebhookTelemetry(app, form.Id, status, sanitizeWebhookError(err, whURL, whSecret))
	if err != nil {
		return nil, badReq("Webhook test failed: " + sanitizeWebhookError(err, whURL, whSecret))
	}
	reloaded, _ := app.FindRecordById("forms", form.Id)
	if reloaded != nil {
		return map[string]any{"ok": true, "sent": []string{"webhook"}, "status_code": status, "form": formToMap(reloaded)}, nil
	}
	return map[string]any{"ok": true, "sent": []string{"webhook"}, "status_code": status}, nil
}

func applyFormSettingsPatch(cur *FormSettings, sMap map[string]any) error {
	if v, ok := sMap["showProgress"].(bool); ok {
		cur.ShowProgress = v
	}
	if v, ok := sMap["allowEmbed"].(bool); ok {
		cur.AllowEmbed = v
	}
	if rawLayout, exists := sMap["layout"]; exists {
		layoutStr, ok := rawLayout.(string)
		if !ok {
			return badReq(`settings.layout must be "conversational" or "classic"`)
		}
		normalized, err := ValidateFormLayout(layoutStr)
		if err != nil {
			return badReq(err.Error())
		}
		cur.Layout = normalized
	}
	if rawCT, exists := sMap["customTheme"]; exists {
		ct, err := ParseCustomThemeInput(rawCT)
		if err != nil {
			return badReq(err.Error())
		}
		cur.CustomTheme = ct
	}
	if rawRC, exists := sMap["requireChallenge"]; exists {
		b, ok := rawRC.(bool)
		if !ok {
			return badReq("settings.requireChallenge must be a boolean")
		}
		cur.RequireChallenge = &b
	}
	if rawMS, exists := sMap["minSubmitMs"]; exists {
		var n int
		switch x := rawMS.(type) {
		case float64:
			n = int(x)
		case int:
			n = x
		case int64:
			n = int(x)
		default:
			return badReq("settings.minSubmitMs must be an integer between 0 and 60000")
		}
		if n < 0 || n > MaxMinSubmitMs {
			return badReq("settings.minSubmitMs must be between 0 and 60000")
		}
		cur.MinSubmitMs = &n
	}
	if rawBD, exists := sMap["blockedDomains"]; exists {
		if rawBD == nil {
			cur.BlockedDomains = nil
		} else if list, ok := rawBD.([]any); ok {
			strs := make([]string, 0, len(list))
			for _, item := range list {
				s, ok := item.(string)
				if !ok {
					return badReq("settings.blockedDomains must be an array of domain or email strings")
				}
				strs = append(strs, s)
			}
			cur.BlockedDomains = NormalizeBlockedDomains(strs)
		} else if list, ok := rawBD.([]string); ok {
			cur.BlockedDomains = NormalizeBlockedDomains(list)
		} else if s, ok := rawBD.(string); ok {
			cur.BlockedDomains = NormalizeBlockedDomains([]string{s})
		} else {
			return badReq("settings.blockedDomains must be an array of strings or comma/newline-separated string")
		}
	}
	return nil
}

func loadActiveForm(app core.App, input map[string]any) (*core.Record, error) {
	fid := strings.TrimSpace(strVal(input["form_id"]))
	if fid == "" {
		return nil, badReq("form_id is required")
	}
	form, err := app.FindRecordById("forms", fid)
	if err != nil || form.GetString("archived_at") != "" {
		return nil, notFound("Form not found.")
	}
	return form, nil
}

func buildBlockRecord(col *core.Collection, formID string, position int, bm map[string]any, hasWelcome, hasEnd *bool) (*core.Record, error) {
	bType := strings.TrimSpace(strVal(bm["type"]))
	if err := ValidateBlockType(bType); err != nil {
		return nil, badReq(err.Error())
	}
	if bType == "welcome" {
		if *hasWelcome {
			return nil, badReq("a form may have at most one welcome screen")
		}
		*hasWelcome = true
	}
	if bType == "end" {
		if *hasEnd {
			return nil, badReq("a form may have at most one end screen")
		}
		*hasEnd = true
	}
	title := strVal(bm["title"])
	if utf8.RuneCountInString(title) > MaxBlockTitleLen {
		return nil, badReq("block title exceeds 300 characters")
	}
	desc := strVal(bm["description"])
	if utf8.RuneCountInString(desc) > MaxBlockDescLen {
		return nil, badReq("block description exceeds 1000 characters")
	}
	req, _ := bm["required"].(bool)
	if !IsQuestionBlock(bType) {
		req = false
	}
	opts := BlockOptions{ImageSide: "none"}
	if bType == "welcome" {
		opts.ButtonLabel = "Start"
	} else if bType == "short_text" {
		opts.MaxLength = 120
	} else if bType == "long_text" {
		opts.MaxLength = 2000
	} else if bType == "multiple_choice" || bType == "checkboxes" || bType == "dropdown" {
		opts.Choices = []string{"Option A", "Option B"}
	}
	if rawOpts, ok := bm["options"].(map[string]any); ok {
		var err error
		opts, err = mergeBlockOptions(bType, opts, rawOpts)
		if err != nil {
			return nil, badReq(err.Error())
		}
	}
	optsBytes, _ := json.Marshal(opts)
	rec := core.NewRecord(col)
	rec.Set("form_id", formID)
	rec.Set("position", position)
	rec.Set("type", bType)
	rec.Set("title", title)
	rec.Set("description", desc)
	rec.Set("required", req)
	rec.Set("options_json", string(optsBytes))
	return rec, nil
}

func mergeBlockOptions(bType string, cur BlockOptions, patch map[string]any) (BlockOptions, error) {
	if v, ok := patch["placeholder"].(string); ok {
		cur.Placeholder = v
	}
	if v, ok := patch["buttonLabel"].(string); ok {
		cur.ButtonLabel = v
	}
	if v, ok := patch["imageSide"].(string); ok {
		cur.ImageSide = v
	}
	if v, exists := patch["maxLength"]; exists && v != nil {
		cur.MaxLength = intVal(v, cur.MaxLength)
	}
	if rawChoices, exists := patch["choices"]; exists {
		switch ch := rawChoices.(type) {
		case []any:
			out := make([]string, 0, len(ch))
			for _, item := range ch {
				out = append(out, strVal(item))
			}
			cur.Choices = out
		case []string:
			cur.Choices = ch
		}
	}
	return ValidateBlockOptions(bType, cur)
}

func normalizeBlockPositions(app core.App, formID string) error {
	blocks, err := findActiveBlocks(app, formID)
	if err != nil {
		return err
	}
	for i, b := range blocks {
		if b.GetInt("position") != i {
			b.Set("position", i)
			if err := app.Save(b); err != nil {
				return err
			}
		}
	}
	return nil
}

func blocksToMaps(blocks []*core.Record) []map[string]any {
	out := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		out = append(out, blockToMap(b, ""))
	}
	return out
}

func exportResponsesCSV(app core.App, formID string, includeUnfinished bool) (filename string, data []byte, err error) {
	form, err := app.FindRecordById("forms", formID)
	if err != nil {
		return "", nil, notFound("Form not found.")
	}
	blocks, err := findActiveBlocks(app, form.Id)
	if err != nil {
		return "", nil, err
	}
	questions := make([]*core.Record, 0, len(blocks))
	for _, b := range blocks {
		if IsQuestionBlock(b.GetString("type")) {
			questions = append(questions, b)
		}
	}
	filter := "form_id = {:fid} && archived_at = '' && status != 'spam'"
	if !includeUnfinished {
		filter = "form_id = {:fid} && archived_at = '' && status = 'completed'"
	}
	resps, err := app.FindRecordsByFilter("form_responses", filter, "-started_at", 50000, 0, dbx.Params{"fid": form.Id})
	if err != nil {
		return "", nil, err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"Response ID", "Status", "Started At", "Completed At"}
	for _, q := range questions {
		t := strings.TrimSpace(q.GetString("title"))
		if t == "" {
			t = q.GetString("type")
		}
		header = append(header, t)
	}
	_ = w.Write(header)
	for _, r := range resps {
		answers := map[string]any{}
		_ = json.Unmarshal([]byte(r.GetString("answers_json")), &answers)
		row := []string{
			r.Id,
			r.GetString("status"),
			r.GetString("started_at"),
			r.GetString("completed_at"),
		}
		for _, q := range questions {
			row = append(row, FormatAnswerForCSV(answers[q.Id]))
		}
		_ = w.Write(row)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", nil, err
	}
	slug := form.GetString("slug")
	if slug == "" {
		slug = form.Id
	}
	return slug + "-responses.csv", buf.Bytes(), nil
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intVal(v any, fallback int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return int(i)
		}
	}
	return fallback
}

// Unused imports guard
var (
	_ = errors.New
	_ = slices.Contains[[]string, string]
	_ = sort.Strings
)
