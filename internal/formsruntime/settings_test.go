package formsruntime

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestMCPRedirectExceptionsOwnerOnlyAndLiveHook(t *testing.T) {
	app := newFormsHarness(t).app
	cursorURI := "cursor://anysphere.cursor-mcp/oauth/callback"

	// Initial read returns empty redirect exceptions.
	res, err := handleRead(app, "settings.get", map[string]any{})
	if err != nil {
		t.Fatalf("settings.get failed: %v", err)
	}
	settings := res.(map[string]any)["settings"].(map[string]any)
	if got := settings["mcp_redirect_exceptions"].([]string); len(got) != 0 {
		t.Fatalf("expected empty redirect exceptions, got %v", got)
	}

	// Agent write is refused with 403 before idempotency replay.
	if _, err := handleWrite(app, "mcp.redirect_exceptions.update", map[string]any{
		"mcp_redirect_exceptions": []string{cursorURI},
	}, "agent", "test-bot", "idem-agent-1"); err == nil {
		t.Fatal("expected agent write to mcp.redirect_exceptions.update to fail")
	} else if ae, ok := err.(*apiError); !ok || ae.Status != 403 {
		t.Fatalf("expected 403 forbidden for agent write, got %v", err)
	}

	// Invalid URIs are rejected with 400.
	for _, bad := range [][]string{
		{"javascript:alert(1)"},
		{"https://example.com/callback"},
		{"not-a-uri"},
	} {
		if _, err := handleWrite(app, "mcp.redirect_exceptions.update", map[string]any{
			"mcp_redirect_exceptions": bad,
		}, "owner", "", ""); err == nil {
			t.Fatalf("expected invalid URI %v to be rejected", bad)
		}
	}

	// Owner can enable Cursor callback; duplicates are deduplicated by Core validator.
	updated, err := handleWrite(app, "mcp.redirect_exceptions.update", map[string]any{
		"mcp_redirect_exceptions": []string{cursorURI, cursorURI},
	}, "owner", "", "")
	if err != nil {
		t.Fatalf("owner update failed: %v", err)
	}
	uSettings := updated.(map[string]any)["settings"].(map[string]any)
	list := uSettings["mcp_redirect_exceptions"].([]string)
	if len(list) != 1 || list[0] != cursorURI {
		t.Fatalf("unexpected saved redirect exceptions: %v", list)
	}

	// Live Core hook returns the stored exception immediately.
	live, err := MCPRedirectExceptions(app)
	if err != nil {
		t.Fatalf("MCPRedirectExceptions hook failed: %v", err)
	}
	if len(live) != 1 || live[0] != cursorURI {
		t.Fatalf("expected live hook [%s], got %v", cursorURI, live)
	}

	// Owner can clear exceptions back to empty.
	if _, err := handleWrite(app, "mcp.redirect_exceptions.update", map[string]any{
		"mcp_redirect_exceptions": []string{},
	}, "owner", "", ""); err != nil {
		t.Fatalf("clear exceptions failed: %v", err)
	}
	liveAfter, err := MCPRedirectExceptions(app)
	if err != nil {
		t.Fatalf("MCPRedirectExceptions after clear failed: %v", err)
	}
	if len(liveAfter) != 0 {
		t.Fatalf("expected empty exceptions after clear, got %v", liveAfter)
	}
}

func TestStatsExcludeArchivedForms(t *testing.T) {
	app := newFormsHarness(t).app

	// Create two forms and seed one completed response on each.
	c1, err := handleWrite(app, "form.create", map[string]any{"title": "Active Form", "slug": "active-form"}, "owner", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f1 := c1.(map[string]any)["form"].(map[string]any)["id"].(string)

	c2, err := handleWrite(app, "form.create", map[string]any{"title": "Archived Form", "slug": "archived-form"}, "owner", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f2 := c2.(map[string]any)["form"].(map[string]any)["id"].(string)

	col, err := app.FindCollectionByNameOrId("form_responses")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		fid, status string
	}{{f1, "completed"}, {f2, "started"}} {
		rec := core.NewRecord(col)
		rec.Set("form_id", entry.fid)
		rec.Set("token_hash", hashToken("token-"+entry.fid))
		rec.Set("status", entry.status)
		rec.Set("answers_json", `{}`)
		rec.Set("started_at", nowUTC())
		if entry.status == "completed" {
			rec.Set("completed_at", nowUTC())
		}
		if err := app.Save(rec); err != nil {
			t.Fatal(err)
		}
	}

	// Archive the second form.
	if _, err := handleWrite(app, "form.archive", map[string]any{"form_id": f2}, "owner", "", ""); err != nil {
		t.Fatal(err)
	}

	// Dashboard summary (even with include_archived=true) excludes archived forms and their responses.
	dash, err := handleRead(app, "dashboard", map[string]any{"include_archived": true})
	if err != nil {
		t.Fatal(err)
	}
	summary := dash.(map[string]any)["summary"].(map[string]any)
	if summary["forms_count"] != 1 || summary["started_count"] != 1 || summary["completed_count"] != 1 || summary["unfinished_count"] != 0 || summary["completion_rate"] != 100 {
		t.Fatalf("unexpected dashboard summary with archived form: %+v", summary)
	}

	// Cross-form responses.list excludes responses of archived forms from stats and list.
	allRes, err := handleRead(app, "responses.list", map[string]any{"status": "all"})
	if err != nil {
		t.Fatal(err)
	}
	allMap := allRes.(map[string]any)
	stats := allMap["stats"].(map[string]any)
	if allMap["total"] != 1 || stats["started"] != 1 || stats["completed"] != 1 || stats["unfinished"] != 0 || stats["completion_rate"] != 100 {
		t.Fatalf("unexpected responses.list stats with archived form: total=%v stats=%+v", allMap["total"], stats)
	}
}
