package formsruntime

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxTitleLen       = 120
	MaxBlockTitleLen  = 300
	MaxBlockDescLen   = 1000
	MaxChoicesCount   = 50
	MaxChoiceLen      = 200
	MaxAnswerBytes    = 8192
	MaxAssetBytes     = 2 << 20 // 2 MiB
	MaxFormsPerSpace  = 500
	MaxBlocksPerForm  = 100
	MaxTextLengthCap  = 5000
)

var (
	SlugPattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	emailPattern    = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	datePattern     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

var ValidThemes = []string{
	"paper", "ink", "sunshine", "ocean", "coral", "forest", "lavender", "dawn", "mist",
}

var ValidBlockTypes = []string{
	"welcome", "end",
	"short_text", "long_text", "email", "number", "date",
	"multiple_choice", "checkboxes", "dropdown", "yes_no",
}

var ValidImageSides = []string{
	"none", "left", "right", "full-left", "full-right",
}

var ReservedSlugs = map[string]bool{
	"api": true, "assets": true, "bundle": true, "oauth": true, "mcp": true,
	"login": true, "logout": true, "signin": true, "signup": true, "admin": true,
	"settings": true, "forms": true, "preview": true, "public": true, "health": true,
	"status": true, "up": true, "well-known": true, "drop": true, "backup": true,
}

// CustomTheme holds optional per-form visual overrides layered on top of a
// form's base theme preset. All fields are strictly validated so the server can
// emit a deterministic same-origin stylesheet at GET /f/{slug}/theme.css.
type CustomTheme struct {
	Bg          string `json:"bg,omitempty"`          // "#rrggbb" or "transparent"
	Text        string `json:"text,omitempty"`        // "#rrggbb"
	Muted       string `json:"muted,omitempty"`       // "#rrggbb"
	Accent      string `json:"accent,omitempty"`      // "#rrggbb"
	AccentText  string `json:"accentText,omitempty"`  // "#rrggbb"
	Field       string `json:"field,omitempty"`       // "#rrggbb"
	FieldBorder string `json:"fieldBorder,omitempty"` // "#rrggbb"
	Font        string `json:"font,omitempty"`        // "" | "sans" | "plex" | "serif" | "mono"
	Radius      string `json:"radius,omitempty"`      // "" | "sm" | "md" | "lg"
}

const (
	DefaultMinSubmitMs = 1500
	MaxMinSubmitMs     = 60000
)

type FormSettings struct {
	ShowProgress     bool         `json:"showProgress"`
	AllowEmbed       bool         `json:"allowEmbed"`
	Layout           string       `json:"layout,omitempty"` // "conversational" (default) or "classic" (all-in-one-step)
	CustomTheme      *CustomTheme `json:"customTheme,omitempty"`
	RequireChallenge *bool        `json:"requireChallenge,omitempty"` // nil defaults to true (PoW enabled)
	MinSubmitMs      *int         `json:"minSubmitMs,omitempty"`      // nil defaults to DefaultMinSubmitMs (1500)
	BlockedDomains   []string     `json:"blockedDomains,omitempty"`
}

func boolPtr(v bool) *bool { return &v }
func intPtr(v int) *int    { return &v }

func (s FormSettings) EffectiveRequireChallenge() bool {
	if s.RequireChallenge == nil {
		return true
	}
	return *s.RequireChallenge
}

func (s FormSettings) EffectiveMinSubmitMs() int {
	if s.MinSubmitMs == nil {
		return DefaultMinSubmitMs
	}
	if *s.MinSubmitMs < 0 {
		return 0
	}
	if *s.MinSubmitMs > MaxMinSubmitMs {
		return MaxMinSubmitMs
	}
	return *s.MinSubmitMs
}

func DefaultFormSettings() FormSettings {
	return FormSettings{
		ShowProgress:     true,
		AllowEmbed:       true,
		Layout:           "conversational",
		RequireChallenge: boolPtr(true),
		MinSubmitMs:      intPtr(DefaultMinSubmitMs),
	}
}

func ValidateFormLayout(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "conversational":
		return "conversational", nil
	case "classic":
		return "classic", nil
	default:
		return "", errors.New(`settings.layout must be "conversational" or "classic"`)
	}
}

func ParseFormSettings(raw string) FormSettings {
	s := DefaultFormSettings()
	if strings.TrimSpace(raw) == "" {
		return s
	}
	_ = json.Unmarshal([]byte(raw), &s)
	if normalized, err := ValidateFormLayout(s.Layout); err == nil {
		s.Layout = normalized
	} else {
		s.Layout = "conversational"
	}
	if s.CustomTheme != nil {
		if cleaned, err := ValidateCustomTheme(s.CustomTheme); err == nil {
			s.CustomTheme = cleaned
		} else {
			s.CustomTheme = nil
		}
	}
	req := s.EffectiveRequireChallenge()
	s.RequireChallenge = &req
	ms := s.EffectiveMinSubmitMs()
	s.MinSubmitMs = &ms
	s.BlockedDomains = NormalizeBlockedDomains(s.BlockedDomains)
	return s
}

func validateThemeColor(field, raw string, allowTransparent bool) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	low := strings.ToLower(v)
	if allowTransparent && low == "transparent" {
		return "transparent", nil
	}
	if !hexColorPattern.MatchString(low) {
		if allowTransparent {
			return "", fmt.Errorf("customTheme.%s must be a #rrggbb hex color or \"transparent\"", field)
		}
		return "", fmt.Errorf("customTheme.%s must be a #rrggbb hex color", field)
	}
	return low, nil
}

// ValidateCustomTheme normalizes and validates a CustomTheme.
// Returns (nil, nil) if input is nil or all fields are empty.
func ValidateCustomTheme(ct *CustomTheme) (*CustomTheme, error) {
	if ct == nil {
		return nil, nil
	}
	var out CustomTheme
	var err error
	if out.Bg, err = validateThemeColor("bg", ct.Bg, true); err != nil {
		return nil, err
	}
	if out.Text, err = validateThemeColor("text", ct.Text, false); err != nil {
		return nil, err
	}
	if out.Muted, err = validateThemeColor("muted", ct.Muted, false); err != nil {
		return nil, err
	}
	if out.Accent, err = validateThemeColor("accent", ct.Accent, false); err != nil {
		return nil, err
	}
	if out.AccentText, err = validateThemeColor("accentText", ct.AccentText, false); err != nil {
		return nil, err
	}
	if out.Field, err = validateThemeColor("field", ct.Field, false); err != nil {
		return nil, err
	}
	if out.FieldBorder, err = validateThemeColor("fieldBorder", ct.FieldBorder, false); err != nil {
		return nil, err
	}
	out.Font = strings.ToLower(strings.TrimSpace(ct.Font))
	switch out.Font {
	case "", "sans", "plex", "serif", "mono":
	default:
		return nil, errors.New("customTheme.font must be one of sans, plex, serif, mono")
	}
	out.Radius = strings.ToLower(strings.TrimSpace(ct.Radius))
	switch out.Radius {
	case "", "sm", "md", "lg":
	default:
		return nil, errors.New("customTheme.radius must be one of sm, md, lg")
	}
	if out == (CustomTheme{}) {
		return nil, nil
	}
	return &out, nil
}

// ParseCustomThemeInput decodes and validates a settings.customTheme JSON input.
// Passing nil or an empty object clears the custom theme (returns nil, nil).
func ParseCustomThemeInput(raw any) (*CustomTheme, error) {
	if raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("settings.customTheme must be an object or null")
	}
	if len(m) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return nil, errors.New("invalid settings.customTheme")
	}
	var ct CustomTheme
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ct); err != nil {
		return nil, fmt.Errorf("invalid settings.customTheme: %w", err)
	}
	return ValidateCustomTheme(&ct)
}

type themePalette struct {
	Bg          string
	Text        string
	Muted       string
	Accent      string
	AccentText  string
	Field       string
	FieldBorder string
}

var baseThemePalettes = map[string]themePalette{
	"paper":    {Bg: "#fafaf8", Text: "#1c242b", Muted: "#5b6670", Accent: "#275d45", AccentText: "#ffffff", Field: "#ffffff", FieldBorder: "#d0d7de"},
	"ink":      {Bg: "#12161b", Text: "#f3f6f9", Muted: "#98a4b0", Accent: "#6ee7b7", AccentText: "#0c1712", Field: "#1b222a", FieldBorder: "#313c47"},
	"sunshine": {Bg: "#fffbeb", Text: "#2c2414", Muted: "#786544", Accent: "#d97706", AccentText: "#ffffff", Field: "#ffffff", FieldBorder: "#ecd9a8"},
	"ocean":    {Bg: "#0f2537", Text: "#f0f7fc", Muted: "#96b8d1", Accent: "#38bdf8", AccentText: "#082032", Field: "#16334a", FieldBorder: "#2a5373"},
	"coral":    {Bg: "#2b1819", Text: "#fff2f0", Muted: "#d9a7a0", Accent: "#fb7185", AccentText: "#2a0c10", Field: "#3b2223", FieldBorder: "#5e383a"},
	"forest":   {Bg: "#13251e", Text: "#eff7f3", Muted: "#98b8aa", Accent: "#4ade80", AccentText: "#0b1f14", Field: "#1b342a", FieldBorder: "#2e5445"},
	"lavender": {Bg: "#1f1b2e", Text: "#f4f2fc", Muted: "#b0a6cf", Accent: "#a78bfa", AccentText: "#161124", Field: "#2b2640", FieldBorder: "#443d63"},
	"dawn":     {Bg: "#fdf5f2", Text: "#2d1f1c", Muted: "#7a5f58", Accent: "#c2410c", AccentText: "#ffffff", Field: "#ffffff", FieldBorder: "#e8cfc7"},
	"mist":     {Bg: "#f1f5f9", Text: "#1e293b", Muted: "#64748b", Accent: "#2563eb", AccentText: "#ffffff", Field: "#ffffff", FieldBorder: "#cbd5e1"},
}

var customThemeFontStacks = map[string]string{
	"sans":  `Inter, ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`,
	"plex":  `"IBM Plex Sans", ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`,
	"serif": `ui-serif, Georgia, Cambria, "Times New Roman", Times, serif`,
	"mono":  `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace`,
}

var customThemeRadiusValues = map[string]string{
	"sm": "6px",
	"md": "10px",
	"lg": "16px",
}

// ThemeCSS deterministically renders the same-origin stylesheet for a published
// form from its validated base preset and optional CustomTheme overrides.
// Only strictly validated values are emitted, preventing CSS injection.
func ThemeCSS(preset string, custom *CustomTheme) string {
	p, ok := baseThemePalettes[preset]
	if !ok {
		p = baseThemePalettes["paper"]
	}
	ct, err := ValidateCustomTheme(custom)
	if err != nil {
		ct = nil
	}
	if ct != nil {
		if ct.Bg != "" {
			p.Bg = ct.Bg
		}
		if ct.Text != "" {
			p.Text = ct.Text
		}
		if ct.Muted != "" {
			p.Muted = ct.Muted
		}
		if ct.Accent != "" {
			p.Accent = ct.Accent
		}
		if ct.AccentText != "" {
			p.AccentText = ct.AccentText
		}
		if ct.Field != "" {
			p.Field = ct.Field
		}
		if ct.FieldBorder != "" {
			p.FieldBorder = ct.FieldBorder
		}
	}

	var b strings.Builder
	b.WriteString("html, body {\n")
	b.WriteString("  background: ")
	b.WriteString(p.Bg)
	b.WriteString(";\n  color: ")
	b.WriteString(p.Text)
	b.WriteString(";\n}\n")
	b.WriteString(":root .pcf-runner, :root .pcf-runner[data-theme] {\n")
	b.WriteString("  --f-bg: ")
	b.WriteString(p.Bg)
	b.WriteString(";\n  --f-text: ")
	b.WriteString(p.Text)
	b.WriteString(";\n  --f-muted: ")
	b.WriteString(p.Muted)
	b.WriteString(";\n  --f-accent: ")
	b.WriteString(p.Accent)
	b.WriteString(";\n  --f-accent-text: ")
	b.WriteString(p.AccentText)
	b.WriteString(";\n  --f-field: ")
	b.WriteString(p.Field)
	b.WriteString(";\n  --f-field-border: ")
	b.WriteString(p.FieldBorder)
	b.WriteString(";\n")
	if ct != nil {
		if stack, ok := customThemeFontStacks[ct.Font]; ok {
			b.WriteString("  --f-font: ")
			b.WriteString(stack)
			b.WriteString(";\n")
		}
		if rad, ok := customThemeRadiusValues[ct.Radius]; ok {
			b.WriteString("  --f-radius: ")
			b.WriteString(rad)
			b.WriteString(";\n")
		}
	}
	b.WriteString("}\n")
	return b.String()
}

type BlockOptions struct {
	Choices     []string `json:"choices,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	MaxLength   int      `json:"maxLength,omitempty"`
	ButtonLabel string   `json:"buttonLabel,omitempty"`
	ImageSide   string   `json:"imageSide,omitempty"`
}

func ParseBlockOptions(raw string) BlockOptions {
	var o BlockOptions
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &o)
	}
	if o.ImageSide == "" {
		o.ImageSide = "none"
	}
	return o
}

func ValidateBlockOptions(blockType string, o BlockOptions) (BlockOptions, error) {
	if o.ImageSide == "" {
		o.ImageSide = "none"
	}
	if !slices.Contains(ValidImageSides, o.ImageSide) {
		return o, fmt.Errorf("invalid imageSide %q", o.ImageSide)
	}
	o.Placeholder = strings.TrimSpace(o.Placeholder)
	if utf8.RuneCountInString(o.Placeholder) > 200 {
		return o, errors.New("placeholder must be at most 200 characters")
	}
	o.ButtonLabel = strings.TrimSpace(o.ButtonLabel)
	if utf8.RuneCountInString(o.ButtonLabel) > 60 {
		return o, errors.New("buttonLabel must be at most 60 characters")
	}
	if o.MaxLength < 0 || o.MaxLength > MaxTextLengthCap {
		return o, fmt.Errorf("maxLength must be between 0 and %d", MaxTextLengthCap)
	}
	if blockType == "multiple_choice" || blockType == "checkboxes" || blockType == "dropdown" {
		if len(o.Choices) > MaxChoicesCount {
			return o, fmt.Errorf("at most %d choices are allowed", MaxChoicesCount)
		}
		clean := make([]string, 0, len(o.Choices))
		for _, ch := range o.Choices {
			ch = strings.TrimSpace(ch)
			if ch == "" {
				continue
			}
			if utf8.RuneCountInString(ch) > MaxChoiceLen {
				return o, fmt.Errorf("each choice must be at most %d characters", MaxChoiceLen)
			}
			clean = append(clean, ch)
		}
		o.Choices = clean
	} else {
		o.Choices = nil
	}
	return o, nil
}

func ValidateSlug(slug string) error {
	if len(slug) < 3 || len(slug) > 60 {
		return errors.New("slug must be 3 to 60 characters")
	}
	if !SlugPattern.MatchString(slug) {
		return errors.New("slug may contain only lowercase letters, digits and single hyphens")
	}
	if ReservedSlugs[slug] {
		return fmt.Errorf("slug %q is reserved", slug)
	}
	return nil
}

func GenerateSlug(title string) string {
	var b strings.Builder
	prevHyphen := true
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevHyphen = false
		} else if !prevHyphen && (unicode.IsSpace(r) || r == '-' || r == '_' || r == '/') {
			b.WriteByte('-')
			prevHyphen = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	base := strings.Trim(b.String(), "-")
	if len(base) < 2 || ReservedSlugs[base] {
		base = "form"
	}
	suffix := randomHex(2)
	slug := base + "-" + suffix
	if len(slug) > 60 {
		slug = strings.TrimRight(slug[:55], "-") + "-" + suffix
	}
	return slug
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func ValidateTheme(theme string) error {
	if !slices.Contains(ValidThemes, theme) {
		return fmt.Errorf("unknown theme %q", theme)
	}
	return nil
}

func ValidateBlockType(blockType string) error {
	if !slices.Contains(ValidBlockTypes, blockType) {
		return fmt.Errorf("unknown block type %q", blockType)
	}
	return nil
}

func IsQuestionBlock(blockType string) bool {
	return blockType != "welcome" && blockType != "end"
}

// ValidateAnswer checks a respondent's answer against the block's type and rules.
func ValidateAnswer(blockType string, required bool, opts BlockOptions, val any) (any, error) {
	if !IsQuestionBlock(blockType) {
		return nil, nil
	}
	encoded, err := json.Marshal(val)
	if err != nil {
		return nil, errors.New("invalid answer encoding")
	}
	if len(encoded) > MaxAnswerBytes {
		return nil, errors.New("answer exceeds maximum size")
	}

	isEmpty := val == nil
	if s, ok := val.(string); ok && strings.TrimSpace(s) == "" {
		isEmpty = true
	}
	if arr, ok := val.([]any); ok && len(arr) == 0 {
		isEmpty = true
	}
	if arr, ok := val.([]string); ok && len(arr) == 0 {
		isEmpty = true
	}

	if isEmpty {
		if required {
			return nil, errors.New("this question is required")
		}
		return nil, nil
	}

	switch blockType {
	case "short_text", "long_text":
		s, ok := val.(string)
		if !ok {
			return nil, errors.New("answer must be text")
		}
		limit := opts.MaxLength
		if limit <= 0 {
			if blockType == "short_text" {
				limit = 120
			} else {
				limit = 2000
			}
		}
		if utf8.RuneCountInString(s) > limit {
			return nil, fmt.Errorf("answer must be at most %d characters", limit)
		}
		return s, nil

	case "email":
		s, ok := val.(string)
		if !ok {
			return nil, errors.New("enter a valid email address")
		}
		s = strings.TrimSpace(s)
		if !emailPattern.MatchString(s) || len(s) > 254 {
			return nil, errors.New("enter a valid email address")
		}
		return s, nil

	case "number":
		switch v := val.(type) {
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, errors.New("enter a valid number")
			}
			return v, nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, errors.New("enter a valid number")
			}
			return f, nil
		default:
			return nil, errors.New("enter a valid number")
		}

	case "date":
		s, ok := val.(string)
		if !ok {
			return nil, errors.New("enter a valid date (YYYY-MM-DD)")
		}
		trimmed := strings.TrimSpace(s)
		if !datePattern.MatchString(trimmed) {
			return nil, errors.New("enter a valid date (YYYY-MM-DD)")
		}
		if _, err := time.Parse("2006-01-02", trimmed); err != nil {
			return nil, errors.New("enter a valid date (YYYY-MM-DD)")
		}
		return trimmed, nil

	case "multiple_choice", "dropdown":
		s, ok := val.(string)
		if !ok {
			return nil, errors.New("choose an option")
		}
		if len(opts.Choices) > 0 && !slices.Contains(opts.Choices, s) {
			return nil, errors.New("chosen option is not valid")
		}
		return s, nil

	case "checkboxes":
		var out []string
		switch v := val.(type) {
		case []string:
			out = v
		case []any:
			out = make([]string, 0, len(v))
			for _, item := range v {
				s, ok := item.(string)
				if !ok {
					return nil, errors.New("choices must be strings")
				}
				out = append(out, s)
			}
		default:
			return nil, errors.New("choose one or more options")
		}
		if len(out) == 0 && required {
			return nil, errors.New("this question is required")
		}
		if len(out) > MaxChoicesCount {
			return nil, errors.New("too many selections")
		}
		for _, s := range out {
			if strings.TrimSpace(s) == "" {
				return nil, errors.New("chosen option is not valid")
			}
			if len(opts.Choices) > 0 && !slices.Contains(opts.Choices, s) {
				return nil, errors.New("chosen option is not valid")
			}
		}
		return out, nil

	case "yes_no":
		b, ok := val.(bool)
		if !ok {
			return nil, errors.New("choose Yes or No")
		}
		return b, nil
	}

	return nil, errors.New("unsupported question type")
}

func FormatAnswerForCSV(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(v, ", ")
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}
