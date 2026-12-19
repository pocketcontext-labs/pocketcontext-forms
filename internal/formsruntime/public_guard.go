package formsruntime

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pocketcontext-labs/pocketcontext-core/wakestream"
	"github.com/pocketcontext-labs/pocketcontext-core/wakewebhook"
	"golang.org/x/time/rate"
)

const (
	publicStartBodyCap   = 2 << 10  // 2 KiB
	publicAnswerBodyCap  = 32 << 10 // 32 KiB
	publicMaxInFlight    = 8
	publicLimiterMaxKeys = 2048
)

type limiterEntry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

type keyedLimiter struct {
	mu      sync.Mutex
	entries map[string]*limiterEntry
	r       rate.Limit
	burst   int
}

func newKeyedLimiter(r rate.Limit, burst int) *keyedLimiter {
	return &keyedLimiter{
		entries: make(map[string]*limiterEntry),
		r:       r,
		burst:   burst,
	}
}

func (k *keyedLimiter) allow(key string) bool {
	now := time.Now()
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.entries) >= publicLimiterMaxKeys {
		cutoff := now.Add(-10 * time.Minute)
		for existingKey, e := range k.entries {
			if e.lastSeen.Before(cutoff) {
				delete(k.entries, existingKey)
			}
		}
		if len(k.entries) >= publicLimiterMaxKeys {
			clear(k.entries)
		}
	}
	entry := k.entries[key]
	if entry == nil {
		entry = &limiterEntry{lim: rate.NewLimiter(k.r, k.burst)}
		k.entries[key] = entry
	}
	entry.lastSeen = now
	return entry.lim.Allow()
}

type publicGuard struct {
	ipRead     *keyedLimiter
	ipWrite    *keyedLimiter
	slugWrite  *keyedLimiter
	badSlug    *rate.Limiter
	writeSem   chan struct{}
}

func newPublicGuard() *publicGuard {
	return &publicGuard{
		ipRead:    newKeyedLimiter(rate.Limit(5), 60),
		ipWrite:   newKeyedLimiter(rate.Limit(2), 30),
		slugWrite: newKeyedLimiter(rate.Limit(10), 100),
		badSlug:   rate.NewLimiter(rate.Limit(2), 40),
		writeSem:  make(chan struct{}, publicMaxInFlight),
	}
}

func clientIP(r *http.Request) string {
	return extractClientIP(r)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

var publicUIDevURL atomic.Value // stores validated loopback Vite URL string in --ui-dev mode

// SetUIDevURL enables live Vite public.html proxying for /f/{slug} during
// explicit --ui-dev development sessions. Production builds leave this empty.
func SetUIDevURL(raw string) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		publicUIDevURL.Store("")
		return
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") || u.Port() == "" {
		return
	}
	publicUIDevURL.Store(fmt.Sprintf("http://127.0.0.1:%s", u.Port()))
}

func currentUIDevURL() string {
	v, _ := publicUIDevURL.Load().(string)
	return v
}

func fetchDevPublicHTML(baseURL string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(baseURL + "/public.html")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vite /public.html returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	// Prevent Cloudflare Rocket Loader from rewriting Vite module scripts on dev tunnels.
	html := strings.ReplaceAll(string(body), "<script type=\"module\"", "<script data-cfasync=\"false\" type=\"module\"")
	return []byte(html), nil
}

func setPublicPageHeaders(w http.ResponseWriter, allowEmbed bool, devHost string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	h.Set("X-Content-Type-Options", "nosniff")
	frameAncestors := "'self'"
	if allowEmbed {
		frameAncestors = "*"
		h.Del("X-Frame-Options")
	} else {
		h.Set("X-Frame-Options", "SAMEORIGIN")
	}
	var csp string
	if devHost != "" {
		csp = "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; worker-src 'self' blob:; img-src 'self' blob:; font-src 'self'; connect-src 'self' wss://" + devHost + " ws://" + devHost + "; base-uri 'none'; form-action 'self'; frame-ancestors " + frameAncestors
	} else {
		csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors " + frameAncestors
	}
	h.Set("Content-Security-Policy", csp)
}

func setPublicJSONHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	h.Set("X-Content-Type-Options", "nosniff")
}

func registerPublicRoutes(e *core.ServeEvent, uiFS fs.FS) {
	guard := newPublicGuard()

	// Public respondent page: /f/{slug}
	servePublicPage := func(re *core.RequestEvent) error {
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if !guard.ipRead.allow(clientIP(re.Request)) {
			setPublicJSONHeaders(re.Response)
			return re.Error(http.StatusTooManyRequests, "Too many requests. Please slow down.", nil)
		}
		allowEmbed := false
		status := http.StatusOK
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			status = http.StatusNotFound
		} else if form, err := findPublishedFormBySlug(re.App, slug); err != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			status = http.StatusNotFound
		} else {
			allowEmbed = ParseFormSettings(form.GetString("settings_json")).AllowEmbed
		}
		devURL := currentUIDevURL()
		devHost := ""
		if devURL != "" {
			devHost = re.Request.Host
		}
		setPublicPageHeaders(re.Response, allowEmbed, devHost)
		var data []byte
		var err error
		if devURL != "" {
			data, err = fetchDevPublicHTML(devURL)
		} else {
			data, err = fs.ReadFile(uiFS, "public.html")
		}
		if err != nil {
			re.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
			re.Response.WriteHeader(status)
			if re.Request.Method != http.MethodHead {
				_, _ = re.Response.Write([]byte("This form is not open.\n"))
			}
			return nil
		}
		re.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
		re.Response.WriteHeader(status)
		if re.Request.Method != http.MethodHead {
			if status == http.StatusOK {
				linkTag := `<link rel="stylesheet" href="/f/` + slug + `/theme.css">`
				html := string(data)
				if idx := strings.Index(strings.ToLower(html), "</head>"); idx >= 0 {
					data = []byte(html[:idx] + "    " + linkTag + "\n  " + html[idx:])
				}
			}
			_, _ = re.Response.Write(data)
		}
		return nil
	}
	e.Router.GET("/f/{slug}", servePublicPage)
	e.Router.HEAD("/f/{slug}", servePublicPage)

	// Public form theme stylesheet: GET/HEAD /f/{slug}/theme.css
	servePublicThemeCSS := func(re *core.RequestEvent) error {
		setPublicJSONHeaders(re.Response)
		if !guard.ipRead.allow(clientIP(re.Request)) {
			return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
		}
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		settings := ParseFormSettings(form.GetString("settings_json"))
		css := ThemeCSS(form.GetString("theme"), settings.CustomTheme)
		re.Response.Header().Set("Content-Type", "text/css; charset=utf-8")
		re.Response.WriteHeader(http.StatusOK)
		if re.Request.Method != http.MethodHead {
			_, _ = re.Response.Write([]byte(css))
		}
		return nil
	}
	e.Router.GET("/f/{slug}/theme.css", servePublicThemeCSS)
	e.Router.HEAD("/f/{slug}/theme.css", servePublicThemeCSS)

	// Public form definition JSON: GET /api/forms/public/{slug}
	e.Router.GET("/api/forms/public/{slug}", func(re *core.RequestEvent) error {
		setPublicJSONHeaders(re.Response)
		if !guard.ipRead.allow(clientIP(re.Request)) {
			return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
		}
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		blocks, err := findActiveBlocks(re.App, form.Id)
		if err != nil {
			return re.InternalServerError("Could not load form.", err)
		}
		blockList := make([]map[string]any, 0, len(blocks))
		for _, b := range blocks {
			blockList = append(blockList, blockToMap(b, slug))
		}
		logoURL := ""
		if aid := form.GetString("logo_asset_id"); aid != "" {
			logoURL = "/f/" + slug + "/assets/" + aid
		}
		settings := ParseFormSettings(form.GetString("settings_json"))
		pubSettings := map[string]any{
			"showProgress":     settings.ShowProgress,
			"layout":           settings.Layout,
			"requireChallenge": settings.EffectiveRequireChallenge(),
		}
		if settings.CustomTheme != nil {
			pubSettings["customTheme"] = settings.CustomTheme
		}
		return re.JSON(http.StatusOK, map[string]any{
			"form": map[string]any{
				"id":       form.Id,
				"title":    form.GetString("title"),
				"slug":     slug,
				"theme":    form.GetString("theme"),
				"logo_url": logoURL,
				"settings": pubSettings,
			},
			"blocks": blockList,
		})
	})

	// Public anti-spam PoW challenge: GET /api/forms/public/{slug}/challenge
	e.Router.GET("/api/forms/public/{slug}/challenge", func(re *core.RequestEvent) error {
		setPublicJSONHeaders(re.Response)
		if !guard.ipRead.allow(clientIP(re.Request)) {
			return re.Error(http.StatusTooManyRequests, "Too many requests. Please retry shortly.", nil)
		}
		if origin := strings.TrimSpace(re.Request.Header.Get("Origin")); origin != "" {
			if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, re.Request.Host) {
				return re.ForbiddenError("Cross-origin form challenges are not allowed.", nil)
			}
		}
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		settings := ParseFormSettings(form.GetString("settings_json"))
		ch, err := issueFormChallenge(re.App, slug, settings.EffectiveMinSubmitMs(), time.Now().UTC())
		if err != nil {
			return re.InternalServerError("Could not issue challenge.", err)
		}
		return re.JSON(http.StatusOK, ch)
	})

	// Public start response: POST /api/forms/public/{slug}/start
	e.Router.POST("/api/forms/public/{slug}/start", func(re *core.RequestEvent) error {
		setPublicJSONHeaders(re.Response)
		ip := clientIP(re.Request)
		if !guard.ipWrite.allow(ip) {
			return re.Error(http.StatusTooManyRequests, "Too many submissions. Please retry shortly.", nil)
		}
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		if !guard.slugWrite.allow(slug) {
			return re.Error(http.StatusTooManyRequests, "This form is busy. Please retry shortly.", nil)
		}
		select {
		case guard.writeSem <- struct{}{}:
			defer func() { <-guard.writeSem }()
		default:
			re.Response.Header().Set("Retry-After", "3")
			return re.Error(http.StatusServiceUnavailable, "Server busy. Please retry shortly.", nil)
		}

		re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, publicStartBodyCap)
		var body struct {
			Honeypot  string `json:"_hp"`
			Challenge string `json:"_challenge"`
			Solution  string `json:"_solution"`
		}
		if re.Request.ContentLength > 0 {
			_ = json.NewDecoder(re.Request.Body).Decode(&body)
		}
		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		settings := ParseFormSettings(form.GetString("settings_json"))
		if checkPublicOrigin(re.Request, settings.AllowEmbed) != "" {
			return re.ForbiddenError("Cross-origin form submissions are not allowed.", nil)
		}
		// Silent honeypot sink: bots filling hidden _hp get a plausible dummy token without DB writes.
		if strings.TrimSpace(body.Honeypot) != "" {
			return re.JSON(http.StatusOK, map[string]any{
				"response_id": "hp_" + randomHex(6),
				"token":       randomHex(32),
			})
		}
		var challengeIssuedMs int64
		if strings.TrimSpace(body.Challenge) != "" || settings.EffectiveRequireChallenge() {
			issuedMs, reason := verifyFormChallenge(re.App, slug, body.Challenge, body.Solution, time.Now().UTC())
			if reason != "" {
				return re.JSON(http.StatusBadRequest, map[string]any{
					"code":    reason,
					"message": "Anti-spam verification failed. Please reload and try again.",
				})
			}
			challengeIssuedMs = issuedMs
		}
		col, err := re.App.FindCollectionByNameOrId("form_responses")
		if err != nil {
			return re.InternalServerError("Responses unavailable.", err)
		}
		rawToken := randomHex(32)
		rec := core.NewRecord(col)
		rec.Set("form_id", form.Id)
		rec.Set("token_hash", hashToken(rawToken))
		rec.Set("status", "started")
		rec.Set("answers_json", "{}")
		rec.Set("started_at", nowUTC())
		if challengeIssuedMs > 0 {
			rec.Set("challenge_issued_ms", challengeIssuedMs)
		}
		if err := re.App.Save(rec); err != nil {
			return re.InternalServerError("Could not start response.", err)
		}
		return re.JSON(http.StatusOK, map[string]any{
			"response_id": rec.Id,
			"token":       rawToken,
		})
	})

	// Public incremental answer save: POST /api/forms/public/{slug}/answer
	e.Router.POST("/api/forms/public/{slug}/answer", func(re *core.RequestEvent) error {
		setPublicJSONHeaders(re.Response)
		ip := clientIP(re.Request)
		if !guard.ipWrite.allow(ip) {
			return re.Error(http.StatusTooManyRequests, "Too many submissions. Please retry shortly.", nil)
		}
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		if ValidateSlug(slug) != nil {
			if !guard.badSlug.Allow() {
				return re.Error(http.StatusTooManyRequests, "Too many requests.", nil)
			}
			return re.NotFoundError("This form is not open.", nil)
		}
		if !guard.slugWrite.allow(slug) {
			return re.Error(http.StatusTooManyRequests, "This form is busy. Please retry shortly.", nil)
		}
		token := strings.TrimSpace(re.Request.Header.Get("X-Forms-Response-Token"))
		if len(token) < 32 || len(token) > 128 {
			return re.UnauthorizedError("Missing or invalid response token.", nil)
		}

		select {
		case guard.writeSem <- struct{}{}:
			defer func() { <-guard.writeSem }()
		default:
			re.Response.Header().Set("Retry-After", "3")
			return re.Error(http.StatusServiceUnavailable, "Server busy. Please retry shortly.", nil)
		}

		re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, publicAnswerBodyCap)
		var body struct {
			ResponseID string         `json:"response_id"`
			BlockID    string         `json:"block_id"`
			Value      any            `json:"value"`
			Answers    map[string]any `json:"answers"`
			Complete   bool           `json:"complete"`
			Honeypot   string         `json:"_hp"`
		}
		if err := json.NewDecoder(re.Request.Body).Decode(&body); err != nil {
			return re.BadRequestError("Invalid JSON body.", err)
		}
		if strings.TrimSpace(body.Honeypot) != "" || strings.HasPrefix(body.ResponseID, "hp_") {
			return re.JSON(http.StatusOK, map[string]any{"ok": true, "status": "completed"})
		}
		respID := strings.TrimSpace(body.ResponseID)
		if respID == "" {
			return re.BadRequestError("response_id is required.", nil)
		}
		bid := strings.TrimSpace(body.BlockID)
		if len(body.Answers) > 0 && bid != "" {
			return re.BadRequestError("Provide either answers or block_id, not both.", nil)
		}
		if len(body.Answers) == 0 && bid == "" && !body.Complete {
			return re.BadRequestError("Provide answers, block_id, or complete.", nil)
		}

		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			return re.NotFoundError("This form is not open.", nil)
		}
		settings := ParseFormSettings(form.GetString("settings_json"))
		if checkPublicOrigin(re.Request, settings.AllowEmbed) != "" {
			return re.ForbiddenError("Cross-origin form submissions are not allowed.", nil)
		}

		actualHash := hashToken(token)
		var savedRespID, savedStatus, savedSpamReason string
		var savedWebhookPayload *WebhookResponsePayload
		err = re.App.RunInTransaction(func(tx core.App) error {
			resp, err := tx.FindFirstRecordByFilter(
				"form_responses",
				"id = {:id} && form_id = {:fid} && archived_at = ''",
				dbx.Params{"id": respID, "fid": form.Id},
			)
			if err != nil {
				return notFound("Response not found.")
			}
			expectedHash := resp.GetString("token_hash")
			if len(expectedHash) != len(actualHash) || subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actualHash)) != 1 {
				return &apiError{Status: http.StatusUnauthorized, Message: "Invalid response token."}
			}
			if st := resp.GetString("status"); st == "completed" || st == "spam" {
				return conflict("This response is already completed.")
			}

			answers := map[string]any{}
			if raw := resp.GetString("answers_json"); raw != "" {
				_ = json.Unmarshal([]byte(raw), &answers)
			}

			activeBlocks, err := findActiveBlocks(tx, form.Id)
			if err != nil {
				return err
			}
			byID := make(map[string]*core.Record, len(activeBlocks))
			for _, b := range activeBlocks {
				byID[b.Id] = b
			}

			if len(body.Answers) > 0 {
				touched := make(map[string]bool, len(body.Answers))
				for rawBID, val := range body.Answers {
					block := byID[strings.TrimSpace(rawBID)]
					if block == nil {
						return badReq("Block does not belong to this form.")
					}
					if !IsQuestionBlock(block.GetString("type")) {
						return badReq("Block is not a question.")
					}
					cleaned, err := ValidateAnswer(
						block.GetString("type"),
						block.GetBool("required"),
						ParseBlockOptions(block.GetString("options_json")),
						val,
					)
					if err != nil {
						return badReq(err.Error())
					}
					if cleaned == nil {
						delete(answers, block.Id)
					} else {
						answers[block.Id] = cleaned
					}
					touched[block.Id] = true
				}
				// Update last_block_id deterministically in block position order.
				for _, b := range activeBlocks {
					if touched[b.Id] {
						resp.Set("last_block_id", b.Id)
					}
				}
			} else if bid != "" {
				block := byID[bid]
				if block == nil {
					return badReq("Block does not belong to this form.")
				}
				if !IsQuestionBlock(block.GetString("type")) {
					return badReq("Block is not a question.")
				}
				cleaned, err := ValidateAnswer(
					block.GetString("type"),
					block.GetBool("required"),
					ParseBlockOptions(block.GetString("options_json")),
					body.Value,
				)
				if err != nil {
					return badReq(err.Error())
				}
				if cleaned == nil {
					delete(answers, block.Id)
				} else {
					answers[block.Id] = cleaned
				}
				resp.Set("last_block_id", block.Id)
			}

			if body.Complete {
				for _, block := range activeBlocks {
					if !IsQuestionBlock(block.GetString("type")) {
						continue
					}
					val, exists := answers[block.Id]
					if !block.GetBool("required") && !exists {
						continue
					}
					cleaned, err := ValidateAnswer(
						block.GetString("type"),
						block.GetBool("required"),
						ParseBlockOptions(block.GetString("options_json")),
						val,
					)
					if err != nil {
						return badReq(err.Error())
					}
					if cleaned == nil {
						delete(answers, block.Id)
					} else {
						answers[block.Id] = cleaned
					}
				}
			}

			encoded, err := json.Marshal(answers)
			if err != nil || len(encoded) > 256*1024 {
				return badReq("Response data exceeds size limit.")
			}
			resp.Set("answers_json", string(encoded))
			if body.Complete {
				spamReason := ""
				if minMs := settings.EffectiveMinSubmitMs(); minMs > 0 {
					nowMs := time.Now().UTC().UnixMilli()
					refMs := int64(resp.GetInt("challenge_issued_ms"))
					if refMs <= 0 {
						if t, perr := time.Parse(time.RFC3339, resp.GetString("started_at")); perr == nil {
							refMs = t.UnixMilli()
						}
					}
					if refMs > 0 && nowMs-refMs < int64(minMs) {
						spamReason = "too_fast"
					}
				}
				if spamReason == "" {
					spamReason = detectAnswerSpam(tx, form.Id, answers, settings.BlockedDomains)
				}
				resp.Set("completed_at", nowUTC())
				if spamReason != "" {
					resp.Set("status", "spam")
					resp.Set("spam_reason", spamReason)
				} else {
					resp.Set("status", "completed")
					resp.Set("spam_reason", "")
				}
				savedSpamReason = spamReason
			}
			if err := tx.Save(resp); err != nil {
				return err
			}
			savedRespID = resp.Id
			savedStatus = resp.GetString("status")
			if body.Complete && savedSpamReason == "" {
				p := buildWebhookResponsePayload(resp.Id, savedStatus, resp.GetString("started_at"), resp.GetString("completed_at"), answers, activeBlocks)
				savedWebhookPayload = &p
			}
			return nil
		})
		if err != nil {
			return writeAPIError(re, err)
		}
		if body.Complete && savedSpamReason == "" {
			wakestream.Ring(re.App, form.Id)
			wakewebhook.Notify(re.App, wakewebhook.Event{
				Event:    "response.completed",
				TopicID:  form.Id,
				RecordID: savedRespID,
				Summary:  fmt.Sprintf("New completed response for form %q", form.GetString("title")),
			})
			if whURL := strings.TrimSpace(form.GetString("notify_webhook_url")); whURL != "" && savedWebhookPayload != nil {
				whSecret := strings.TrimSpace(form.GetString("notify_webhook_secret"))
				whFmt := strings.TrimSpace(form.GetString("notify_webhook_format"))
				go deliverFormResponseWebhookWithRetry(
					re.App,
					form.Id,
					form.GetString("slug"),
					form.GetString("title"),
					whURL,
					whFmt,
					whSecret,
					*savedWebhookPayload,
				)
			}
		}
		publicStatus := savedStatus
		if savedSpamReason != "" {
			publicStatus = "completed"
		}
		return re.JSON(http.StatusOK, map[string]any{
			"ok":     true,
			"status": publicStatus,
		})
	})
}
