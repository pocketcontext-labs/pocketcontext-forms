package formsruntime

import (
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
	SlugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	datePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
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

type FormSettings struct {
	ShowProgress bool `json:"showProgress"`
	AllowEmbed   bool `json:"allowEmbed"`
}

func DefaultFormSettings() FormSettings {
	return FormSettings{ShowProgress: true, AllowEmbed: true}
}

func ParseFormSettings(raw string) FormSettings {
	s := DefaultFormSettings()
	if strings.TrimSpace(raw) == "" {
		return s
	}
	_ = json.Unmarshal([]byte(raw), &s)
	return s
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
		if !ok || !datePattern.MatchString(strings.TrimSpace(s)) {
			return nil, errors.New("enter a valid date (YYYY-MM-DD)")
		}
		return strings.TrimSpace(s), nil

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
