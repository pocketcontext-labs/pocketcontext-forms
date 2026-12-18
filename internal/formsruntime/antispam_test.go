package formsruntime

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pocketcontext-labs/pocketcontext-core/portablebackup"
	"github.com/pocketcontext-labs/pocketcontext-core/sqliteuri"
)

func TestPublicFormAntiSpam(t *testing.T) {
	h := newFormsHarness(t)

	// Create and publish a classic form with default anti-spam + blockedDomains.
	createBody := `{
		"op": "form.create",
		"input": {
			"title": "Contact Us",
			"slug": "contact-us",
			"theme": "paper",
			"settings": {
				"layout": "classic",
				"allowEmbed": true,
				"requireChallenge": true,
				"minSubmitMs": 0,
				"blockedDomains": ["firstleadgen.com", "https://www.SpamLink.example/promo", "bot@exact.test"]
			},
			"blocks": [
				{"type": "short_text", "title": "Name", "required": true},
				{"type": "email", "title": "Email", "required": true},
				{"type": "long_text", "title": "Message", "required": true}
			]
		}
	}`
	cr := h.do("POST", "/api/forms/write", h.token, createBody, nil)
	if cr.Code != 200 {
		t.Fatalf("create failed: %d %s", cr.Code, cr.Body)
	}
	var created struct {
		Form struct {
			ID       string       `json:"id"`
			Settings FormSettings `json:"settings"`
		} `json:"form"`
		Blocks []struct {
			ID string `json:"id"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(cr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Form.Settings.EffectiveRequireChallenge() {
		t.Fatalf("expected requireChallenge=true")
	}
	if len(created.Form.Settings.BlockedDomains) != 3 {
		t.Fatalf("expected 3 normalized blockedDomains, got %+v", created.Form.Settings.BlockedDomains)
	}
	nameID, emailID, msgID := created.Blocks[0].ID, created.Blocks[1].ID, created.Blocks[2].ID

	if pub := h.do("POST", "/api/forms/write", h.token, `{"op":"form.publish","input":{"form_id":"`+created.Form.ID+`"}}`, nil); pub.Code != 200 {
		t.Fatalf("publish failed: %d %s", pub.Code, pub.Body)
	}

	solveStart := func(slug string, headers map[string]string) (int, string, string, string) {
		t.Helper()
		chRes := h.do("GET", "/api/forms/public/"+slug+"/challenge", "", "", nil)
		if chRes.Code != 200 {
			t.Fatalf("challenge failed: %d %s", chRes.Code, chRes.Body)
		}
		var ch struct {
			Token      string `json:"token"`
			Salt       string `json:"salt"`
			Difficulty int    `json:"difficulty"`
		}
		if err := json.Unmarshal(chRes.Body.Bytes(), &ch); err != nil {
			t.Fatal(err)
		}
		sol, err := solveChallenge(ch.Salt, ch.Difficulty)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]string{"_challenge": ch.Token, "_solution": sol})
		res := h.do("POST", "/api/forms/public/"+slug+"/start", "", string(body), headers)
		var out struct {
			ResponseID string `json:"response_id"`
			Token      string `json:"token"`
			Code       string `json:"code"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return res.Code, out.ResponseID, out.Token, ch.Token + "|" + sol
	}

	// 1. Missing / invalid / tampered / replayed PoW rejected with 400 and writes ZERO rows.
	if bad := h.do("POST", "/api/forms/public/contact-us/start", "", `{}`, nil); bad.Code != 400 || !strings.Contains(bad.Body.String(), "challenge_missing") {
		t.Fatalf("expected 400 challenge_missing, got %d %s", bad.Code, bad.Body)
	}
	if bad := h.do("POST", "/api/forms/public/contact-us/start", "", `{"_challenge":"invalid.sig","_solution":"0"}`, nil); bad.Code != 400 || !strings.Contains(bad.Body.String(), "challenge_invalid") {
		t.Fatalf("expected 400 challenge_invalid, got %d %s", bad.Code, bad.Body)
	}

	// Cross-origin Origin header rejected on challenge and start.
	if xorig := h.do("GET", "/api/forms/public/contact-us/challenge", "", "", map[string]string{"Origin": "https://evil.example"}); xorig.Code != 403 {
		t.Fatalf("expected 403 cross-origin challenge, got %d %s", xorig.Code, xorig.Body)
	}
	if xorig := h.do("POST", "/api/forms/public/contact-us/start", "", `{}`, map[string]string{"Origin": "https://evil.example"}); xorig.Code != 403 {
		t.Fatalf("expected 403 cross-origin start, got %d %s", xorig.Code, xorig.Body)
	}

	// Embedded iframe sends Sec-Fetch-Site: cross-site with same-origin Origin; allowed when allowEmbed=true.
	code, respID, tok, usedPair := solveStart("contact-us", map[string]string{
		"Origin":         "http://127.0.0.1:8100",
		"Sec-Fetch-Site": "cross-site",
	})
	if code != 200 || respID == "" || tok == "" {
		t.Fatalf("expected 200 for embedded same-origin start, got %d", code)
	}
	// Replaying the exact same challenge token + solution is rejected.
	pairParts := strings.SplitN(usedPair, "|", 2)
	replayBody, _ := json.Marshal(map[string]string{"_challenge": pairParts[0], "_solution": pairParts[1]})
	if rep := h.do("POST", "/api/forms/public/contact-us/start", "", string(replayBody), nil); rep.Code != 400 || !strings.Contains(rep.Body.String(), "challenge_replayed") {
		t.Fatalf("expected 400 challenge_replayed, got %d %s", rep.Code, rep.Body)
	}

	// Complete legitimate submission.
	okAns, _ := json.Marshal(map[string]any{
		"response_id": respID,
		"answers": map[string]any{
			nameID:  "Ada Lovelace",
			emailID: "ada@example.test",
			msgID:   "Hello, interested in your product!",
		},
		"complete": true,
	})
	if res := h.do("POST", "/api/forms/public/contact-us/answer", "", string(okAns), map[string]string{"X-Forms-Response-Token": tok}); res.Code != 200 {
		t.Fatalf("legit answer failed: %d %s", res.Code, res.Body)
	}

	// 2. Content heuristics + blocklist + repeat_spammer route to status='spam' silently (HTTP 200).
	spamCases := []struct {
		email      string
		msg        string
		wantReason string
	}{
		{"bb@example.test", "Check [url=https://bad.example]click here[/url]", "bbcode"},
		{"links@example.test", "Visit https://a.test https://b.test https://c.test now!", "too_many_links"},
		{"sales@firstleadgen.com", "Quick experiment on your contact form", "blocked_sender"},
		{"innocent@gmail.com", "See https://spamlink.example/deal for details", "blocked_sender"},
		{"bot@exact.test", "Normal looking message from exact blocked email", "blocked_sender"},
		{"bb@example.test", "Clean second message from prior spammer email", "repeat_spammer"},
	}
	for _, tc := range spamCases {
		sc, sid, stok, _ := solveStart("contact-us", nil)
		if sc != 200 {
			t.Fatalf("start for %s failed: %d", tc.wantReason, sc)
		}
		body, _ := json.Marshal(map[string]any{
			"response_id": sid,
			"answers": map[string]any{
				nameID:  "Spammer",
				emailID: tc.email,
				msgID:   tc.msg,
			},
			"complete": true,
		})
		res := h.do("POST", "/api/forms/public/contact-us/answer", "", string(body), map[string]string{"X-Forms-Response-Token": stok})
		if res.Code != 200 {
			t.Fatalf("spam case %s: expected silent 200, got %d %s", tc.wantReason, res.Code, res.Body)
		}
		rec, err := h.app.FindRecordById("form_responses", sid)
		if err != nil {
			t.Fatal(err)
		}
		if rec.GetString("status") != "spam" || rec.GetString("spam_reason") != tc.wantReason {
			t.Fatalf("spam case %s: got status=%q reason=%q", tc.wantReason, rec.GetString("status"), rec.GetString("spam_reason"))
		}
	}

	// 3. Too-fast submission flagged when minSubmitMs > 0, and Sec-Fetch-Site rejected when allowEmbed=false.
	upd := h.do("POST", "/api/forms/write", h.token, `{
		"op": "form.update",
		"input": {
			"form_id": "`+created.Form.ID+`",
			"settings": {"allowEmbed": false, "minSubmitMs": 10000}
		}
	}`, nil)
	if upd.Code != 200 {
		t.Fatalf("update failed: %d %s", upd.Code, upd.Body)
	}
	if xsite := h.do("POST", "/api/forms/public/contact-us/start", "", `{}`, map[string]string{"Sec-Fetch-Site": "cross-site"}); xsite.Code != 403 {
		t.Fatalf("expected 403 Sec-Fetch-Site cross-site when allowEmbed=false, got %d %s", xsite.Code, xsite.Body)
	}
	sc, fastID, fastTok, _ := solveStart("contact-us", map[string]string{"Sec-Fetch-Site": "same-origin"})
	if sc != 200 {
		t.Fatalf("fast start failed: %d", sc)
	}
	fastBody, _ := json.Marshal(map[string]any{
		"response_id": fastID,
		"answers": map[string]any{
			nameID:  "Fast Bot",
			emailID: "fast@example.test",
			msgID:   "Instant submit",
		},
		"complete": true,
	})
	if res := h.do("POST", "/api/forms/public/contact-us/answer", "", string(fastBody), map[string]string{"X-Forms-Response-Token": fastTok}); res.Code != 200 {
		t.Fatalf("fast answer failed: %d", res.Code)
	}
	fastRec, _ := h.app.FindRecordById("form_responses", fastID)
	if fastRec.GetString("status") != "spam" || fastRec.GetString("spam_reason") != "too_fast" {
		t.Fatalf("expected too_fast spam, got status=%q reason=%q", fastRec.GetString("status"), fastRec.GetString("spam_reason"))
	}

	// 4. Stats, normal responses.list, and CSV exclude spam; status=spam lists them.
	listNormal := h.do("POST", "/api/forms/read", h.token, `{"op":"responses.list","input":{"form_id":"`+created.Form.ID+`","status":"all"}}`, nil)
	var ln struct {
		Total int `json:"total"`
		Stats struct {
			Started   int `json:"started"`
			Completed int `json:"completed"`
			Spam      int `json:"spam"`
		} `json:"stats"`
	}
	_ = json.Unmarshal(listNormal.Body.Bytes(), &ln)
	if ln.Total != 1 || ln.Stats.Started != 1 || ln.Stats.Completed != 1 || ln.Stats.Spam != 7 {
		t.Fatalf("unexpected normal stats (spam should be excluded): %+v", ln)
	}

	listSpam := h.do("POST", "/api/forms/read", h.token, `{"op":"responses.list","input":{"form_id":"`+created.Form.ID+`","status":"spam"}}`, nil)
	var ls struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(listSpam.Body.Bytes(), &ls)
	if ls.Total != 7 {
		t.Fatalf("expected 7 spam rows, got %d", ls.Total)
	}

	csvRes := h.do("GET", "/api/forms/export/"+created.Form.ID+".csv?unfinished=1", h.token, "", nil)
	if csvRes.Code != 200 || !strings.Contains(csvRes.Body.String(), "Ada Lovelace") || strings.Contains(csvRes.Body.String(), "firstleadgen.com") {
		t.Fatalf("CSV should exclude spam: %s", csvRes.Body.String())
	}

	// 5. Manual response.mark_spam and response.unmark_spam ops.
	if ms := h.do("POST", "/api/forms/write", h.token, `{"op":"response.mark_spam","input":{"response_id":"`+respID+`"}}`, nil); ms.Code != 200 {
		t.Fatalf("mark_spam failed: %d %s", ms.Code, ms.Body)
	}
	marked, _ := h.app.FindRecordById("form_responses", respID)
	if marked.GetString("status") != "spam" || marked.GetString("spam_reason") != "manual" {
		t.Fatalf("expected manual spam, got %q / %q", marked.GetString("status"), marked.GetString("spam_reason"))
	}
	if um := h.do("POST", "/api/forms/write", h.token, `{"op":"response.unmark_spam","input":{"response_id":"`+respID+`"}}`, nil); um.Code != 200 {
		t.Fatalf("unmark_spam failed: %d %s", um.Code, um.Body)
	}
	unmarked, _ := h.app.FindRecordById("form_responses", respID)
	if unmarked.GetString("status") != "completed" || unmarked.GetString("spam_reason") != "" {
		t.Fatalf("expected restored completed, got %q / %q", unmarked.GetString("status"), unmarked.GetString("spam_reason"))
	}

	// 6. Portable backup scrubs challenge_secret from forms_settings.
	zipPath := filepath.Join(t.TempDir(), "forms-antispam.zip")
	liveDB := filepath.Join(h.app.DataDir(), "data.db")
	if err := CreateFormsPortableBackup(context.Background(), zipPath, liveDB, h.projectDir, h.cacheDir, nil, portablebackup.DefaultMaxBytes); err != nil {
		t.Fatalf("portable backup: %v", err)
	}
	ext, err := portablebackup.ExtractAndValidate(context.Background(), zipPath, t.TempDir(), portablebackup.ExtractOptions{ExpectedApp: "forms", MaxBytes: portablebackup.DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract backup: %v", err)
	}
	u := sqliteuri.File(ext.DBPath)
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var secret string
	if err := db.QueryRow(`SELECT COALESCE(challenge_secret, '') FROM forms_settings WHERE singleton = 'settings'`).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret != "" {
		t.Fatalf("challenge_secret must be scrubbed in portable backups, got len=%d", len(secret))
	}
}

func TestExtractClientIPProxyTrust(t *testing.T) {
	req1 := httptest.NewRequest(http.MethodPost, "/api/forms/public/x/start", nil)
	req1.RemoteAddr = "127.0.0.1:43210"
	req1.Header.Set("CF-Connecting-IP", "203.0.113.42")
	req1.Header.Set("X-Forwarded-For", "198.51.100.5, 10.0.0.2")
	if got := extractClientIP(req1); got != "203.0.113.42" {
		t.Fatalf("trusted proxy CF-Connecting-IP = %q, want 203.0.113.42", got)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/forms/public/x/start", nil)
	req2.RemoteAddr = "127.0.0.1:43210"
	req2.Header.Set("X-Forwarded-For", "198.51.100.5, 198.51.100.9, 10.0.0.2")
	if got := extractClientIP(req2); got != "198.51.100.9" {
		t.Fatalf("trusted proxy XFF = %q, want 198.51.100.9", got)
	}

	req3 := httptest.NewRequest(http.MethodPost, "/api/forms/public/x/start", nil)
	req3.RemoteAddr = "198.51.100.77:55555"
	req3.Header.Set("CF-Connecting-IP", "203.0.113.99")
	if got := extractClientIP(req3); got != "198.51.100.77" {
		t.Fatalf("untrusted peer must ignore proxy headers, got %q", got)
	}
}
