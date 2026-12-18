package formsruntime

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	formChallengeDifficulty  = 12 // ~4,096 hashes avg (~60-150ms in browser crypto.subtle, 1 hash on server)
	formChallengeTTL         = 2 * time.Hour
	formChallengeMaxUsed     = 16384
	challengeSecretStoreKey  = "forms.antispam.challenge_secret"
	challengeNonceCacheStore = "forms.antispam.challenge_nonces"
)

var (
	bbcodeLinkRe = regexp.MustCompile(`(?i)\[(?:url|link)(?:=[^\]]*)?\]`)
	rawURLRe     = regexp.MustCompile(`(?i)https?://[^\s<>"'\)\]]+`)
	inlineEmailRe = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
)

type challengeNonceCache struct {
	mu   sync.Mutex
	used map[string]int64 // nonceID -> expMs
}

func getChallengeNonceCache(app core.App) *challengeNonceCache {
	if existing, ok := app.Store().Get(challengeNonceCacheStore).(*challengeNonceCache); ok && existing != nil {
		return existing
	}
	c := &challengeNonceCache{used: map[string]int64{}}
	app.Store().Set(challengeNonceCacheStore, c)
	return c
}

func (c *challengeNonceCache) consume(nonceID string, expMs, nowMs int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.used) >= formChallengeMaxUsed {
		for k, exp := range c.used {
			if exp <= nowMs {
				delete(c.used, k)
			}
		}
		if len(c.used) >= formChallengeMaxUsed {
			c.used = map[string]int64{}
		}
	}
	if _, exists := c.used[nonceID]; exists {
		return false
	}
	c.used[nonceID] = expMs
	return true
}

func getChallengeSecret(app core.App) ([]byte, error) {
	if cached, ok := app.Store().Get(challengeSecretStoreKey).([]byte); ok && len(cached) >= 32 {
		return cached, nil
	}
	rec, err := ensureSettingsRecord(app)
	if err != nil {
		return nil, err
	}
	hexSecret := strings.TrimSpace(rec.GetString("challenge_secret"))
	if hexSecret != "" {
		if raw, err := hex.DecodeString(hexSecret); err == nil && len(raw) >= 32 {
			app.Store().Set(challengeSecretStoreKey, raw)
			return raw, nil
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	rec.Set("challenge_secret", hex.EncodeToString(raw))
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	app.Store().Set(challengeSecretStoreKey, raw)
	return raw, nil
}

func signChallengePayload(secret []byte, payload string) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func hasLeadingZeroBits(sum [32]byte, bits int) bool {
	if bits <= 0 {
		return true
	}
	if bits > 256 {
		return false
	}
	fullBytes := bits / 8
	remBits := bits % 8
	for i := 0; i < fullBytes; i++ {
		if sum[i] != 0 {
			return false
		}
	}
	if remBits > 0 {
		mask := byte(0xff << (8 - remBits))
		if sum[fullBytes]&mask != 0 {
			return false
		}
	}
	return true
}

func issueFormChallenge(app core.App, slug string, minSubmitMs int, now time.Time) (map[string]any, error) {
	secret, err := getChallengeSecret(app)
	if err != nil {
		return nil, err
	}
	saltBytes := make([]byte, 16)
	nonceBytes := make([]byte, 12)
	if _, err := rand.Read(saltBytes); err != nil {
		return nil, err
	}
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	salt := hex.EncodeToString(saltBytes)
	nonceID := hex.EncodeToString(nonceBytes)
	issuedMs := now.UTC().UnixMilli()
	expMs := issuedMs + formChallengeTTL.Milliseconds()
	if minSubmitMs < 0 {
		minSubmitMs = 0
	}

	payload := fmt.Sprintf("v1|%s|%s|%d|%d|%d|%s", slug, salt, formChallengeDifficulty, issuedMs, expMs, nonceID)
	sig := signChallengePayload(secret, payload)
	token := base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(sig)

	return map[string]any{
		"token":         token,
		"salt":          salt,
		"difficulty":    formChallengeDifficulty,
		"min_submit_ms": minSubmitMs,
		"expires_at":    time.UnixMilli(expMs).UTC().Format(time.RFC3339),
	}, nil
}

// verifyFormChallenge validates the signed HMAC challenge token, single-use nonce,
// and SHA-256 Proof-of-Work solution. Returns (issuedMs, "") on success or (0, reason).
func verifyFormChallenge(app core.App, expectedSlug, token, solution string, now time.Time) (int64, string) {
	token = strings.TrimSpace(token)
	solution = strings.TrimSpace(solution)
	if token == "" {
		return 0, "challenge_missing"
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return 0, "challenge_invalid"
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, "challenge_invalid"
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, "challenge_invalid"
	}
	secret, err := getChallengeSecret(app)
	if err != nil {
		return 0, "challenge_invalid"
	}
	payload := string(payloadBytes)
	expectedSig := signChallengePayload(secret, payload)
	if !hmac.Equal(sigBytes, expectedSig) {
		return 0, "challenge_invalid"
	}

	fields := strings.Split(payload, "|")
	if len(fields) != 7 || fields[0] != "v1" {
		return 0, "challenge_invalid"
	}
	slug := fields[1]
	salt := fields[2]
	difficulty, err1 := strconv.Atoi(fields[3])
	issuedMs, err2 := strconv.ParseInt(fields[4], 10, 64)
	expMs, err3 := strconv.ParseInt(fields[5], 10, 64)
	nonceID := fields[6]
	if err1 != nil || err2 != nil || err3 != nil || slug != expectedSlug || salt == "" || nonceID == "" || difficulty < 1 || difficulty > 28 {
		return 0, "challenge_invalid"
	}

	nowMs := now.UTC().UnixMilli()
	if nowMs > expMs {
		return 0, "challenge_expired"
	}
	if solution == "" || len(solution) > 64 {
		return 0, "challenge_pow"
	}
	sum := sha256.Sum256([]byte(salt + ":" + solution))
	if !hasLeadingZeroBits(sum, difficulty) {
		return 0, "challenge_pow"
	}
	if !getChallengeNonceCache(app).consume(nonceID, expMs, nowMs) {
		return 0, "challenge_replayed"
	}
	return issuedMs, ""
}

// solveChallenge finds a valid PoW solution for a given salt and difficulty (tests/tooling).
func solveChallenge(salt string, difficulty int) (string, error) {
	if salt == "" || difficulty < 1 || difficulty > 24 {
		return "", errors.New("invalid challenge parameters")
	}
	for i := uint64(0); i < 1<<24; i++ {
		cand := strconv.FormatUint(i, 10)
		sum := sha256.Sum256([]byte(salt + ":" + cand))
		if hasLeadingZeroBits(sum, difficulty) {
			return cand, nil
		}
	}
	return "", errors.New("could not solve challenge")
}

// isTrustedProxyIP returns true when the immediate TCP peer is loopback or an
// RFC1918/link-local reverse proxy (e.g. NibRunner, Caddy, Cloudflare Tunnel).
func isTrustedProxyIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// extractClientIP resolves the caller's IP for rate limiting, honoring
// CF-Connecting-IP and X-Forwarded-For only when the direct peer is a trusted
// local/private reverse proxy.
func extractClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if isTrustedProxyIP(host) {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(cf) != nil {
			return cf
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if net.ParseIP(cand) != nil && !isTrustedProxyIP(cand) {
					return cand
				}
			}
			if first := strings.TrimSpace(parts[0]); net.ParseIP(first) != nil {
				return first
			}
		}
	}
	return host
}

// checkPublicOrigin rejects cross-origin writes. When allowEmbed is true,
// embedded iframes on third-party sites legitimately send Sec-Fetch-Site:
// cross-site while their Origin header still matches r.Host, so we enforce
// Origin equality always and Sec-Fetch-Site: same-origin when embedding is off.
func checkPublicOrigin(r *http.Request, allowEmbed bool) string {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return "cross_site"
		}
	}
	if !allowEmbed {
		if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && !strings.EqualFold(sfs, "same-origin") {
			return "cross_site"
		}
	}
	return ""
}

// NormalizeBlockedDomains cleans, lowercases, deduplicates, and caps a list of
// blocked domains or exact sender email addresses.
func NormalizeBlockedDomains(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		for _, tok := range strings.FieldsFunc(item, func(r rune) bool {
			return r == ',' || r == '\n' || r == '\r' || r == ';' || r == ' ' || r == '\t'
		}) {
			s := strings.ToLower(strings.TrimSpace(tok))
			s = strings.TrimPrefix(s, "https://")
			s = strings.TrimPrefix(s, "http://")
			if idx := strings.IndexByte(s, '/'); idx >= 0 {
				s = s[:idx]
			}
			s = strings.TrimPrefix(s, "www.")
			s = strings.Trim(s, ".")
			if s == "" || len(s) > 120 || !strings.Contains(s, ".") {
				continue
			}
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
				if len(out) >= 200 {
					return out
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func collectAnswerStrings(answers map[string]any) []string {
	out := make([]string, 0, len(answers))
	for _, v := range answers {
		switch x := v.(type) {
		case string:
			if s := strings.TrimSpace(x); s != "" {
				out = append(out, s)
			}
		case []any:
			for _, item := range x {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
		case []string:
			for _, item := range x {
				if s := strings.TrimSpace(item); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// detectAnswerSpam runs zero-dependency server-side heuristics, domain/email
// blocklist checks, and repeat-spammer detection across all submitted answers.
func detectAnswerSpam(app core.App, formID string, answers map[string]any, blockedDomains []string) string {
	texts := collectAnswerStrings(answers)
	urlCount := 0
	var emails []string
	var hosts []string
	seenEmail := map[string]bool{}

	for _, s := range texts {
		if bbcodeLinkRe.MatchString(s) {
			return "bbcode"
		}
		urls := rawURLRe.FindAllString(s, -1)
		urlCount += len(urls)
		for _, raw := range urls {
			if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
				hosts = append(hosts, strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
			}
		}
		for _, em := range inlineEmailRe.FindAllString(s, -1) {
			low := strings.ToLower(strings.TrimSpace(em))
			if low != "" && !seenEmail[low] {
				seenEmail[low] = true
				emails = append(emails, low)
			}
		}
	}
	if urlCount >= 3 {
		return "too_many_links"
	}
	if len(blockedDomains) > 0 && matchesBlockedEntries(blockedDomains, emails, hosts) {
		return "blocked_sender"
	}
	if len(emails) > 0 && isRepeatSpammer(app, formID, emails) {
		return "repeat_spammer"
	}
	return ""
}

func matchesBlockedEntries(blocked []string, emails, hosts []string) bool {
	for _, entry := range blocked {
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "@") {
			for _, em := range emails {
				if em == entry {
					return true
				}
			}
			continue
		}
		dom := strings.TrimPrefix(strings.ToLower(entry), "www.")
		for _, em := range emails {
			if at := strings.LastIndex(em, "@"); at > 0 && at+1 < len(em) {
				senderDom := strings.TrimPrefix(em[at+1:], "www.")
				if senderDom == dom || strings.HasSuffix(senderDom, "."+dom) {
					return true
				}
			}
		}
		for _, h := range hosts {
			if h == dom || strings.HasSuffix(h, "."+dom) {
				return true
			}
		}
	}
	return false
}

func isRepeatSpammer(app core.App, formID string, emails []string) bool {
	if len(emails) == 0 {
		return false
	}
	spamRows, err := app.FindRecordsByFilter(
		"form_responses",
		"status = 'spam' && archived_at = ''",
		"-created",
		500,
		0,
	)
	if err != nil || len(spamRows) == 0 {
		return false
	}
	_ = formID
	_ = dbx.Params{}
	for _, r := range spamRows {
		lowerJSON := strings.ToLower(r.GetString("answers_json"))
		for _, em := range emails {
			if strings.Contains(lowerJSON, `"`+em+`"`) {
				return true
			}
		}
	}
	return false
}
