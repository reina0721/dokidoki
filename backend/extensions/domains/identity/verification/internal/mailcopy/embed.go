package mailcopy

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed locales/*.json verification.html verification.txt
var assets embed.FS

type message struct {
	Subject     string `json:"subject"`
	Instruction string `json:"instruction"`
}

type expiryCopy struct {
	Notice       string
	Minute       string
	Second       string
	Millisecond  string
	Separator    *string
	PluralSuffix *string
}

type languagePack struct {
	ExpiryV2 expiryCopy         `json:"expiryV2"`
	Notice   string             `json:"notice"`
	Messages map[string]message `json:"messages"`
}

const ResourceID = "verification.mail"

var supportedLocales = [...]string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "vi", "id", "fr", "yue"}

var scenarios = [...]string{
	"SendRegistrationVerificationCode",
	"SendChangeEmailVerificationCode",
	"SendChangePasswordVerificationCode",
	"SendResetPasswordVerificationCode",
	"SendLoginVerificationCode",
	"SendDisableUserEmail2FAVerificationCode",
	"SendGeneral2FAEmailVerificationCode",
	"SendGeneralEmailVerificationCode",
}

// Resource carries only the loader during binding. Verification owns the
// HTML/plain-text layouts, translations, required scenarios, and field mappings.
func Resource() expression.Resource {
	return expression.Resource{ID: ResourceID, Load: func() (expression.Definition, error) { return definition(assets) }}
}

func definition(files fs.FS) (expression.Definition, error) {
	htmlLayout, err := fs.ReadFile(files, "verification.html")
	if err != nil {
		return expression.Definition{}, err
	}
	textLayout, err := fs.ReadFile(files, "verification.txt")
	if err != nil {
		return expression.Definition{}, err
	}
	const expiryNotice = `{{define "notice"}}{{.ExpiryPrefix}}{{.TTLCount}}{{.Separator}}{{if eq .TTLUnit "minute"}}{{.Minute}}{{else if eq .TTLUnit "second"}}{{.Second}}{{else}}{{.Millisecond}}{{end}}{{if .TTLPlural}}{{.PluralSuffix}}{{end}}{{.ExpirySuffix}}{{end}}`
	d := expression.Definition{
		Programs: map[string]expression.Source{
			"subject": {Body: "DokiDoki · {{.Subject}}", Static: true},
			"html":    {Body: string(htmlLayout) + expiryNotice, HTML: true},
			"text":    {Body: string(textLayout) + expiryNotice, HTML: false},
		},
		Parameters: []string{"Code", "TTLCount", "TTLUnit", "TTLPlural"},
		Messages:   make(map[expression.Key]map[string]string, len(supportedLocales)*len(scenarios)),
	}
	for _, locale := range supportedLocales {
		data, err := fs.ReadFile(files, "locales/"+locale+".json")
		if err != nil {
			return expression.Definition{}, err
		}
		var pack languagePack
		if err := json.Unmarshal(data, &pack); err != nil {
			return expression.Definition{}, fmt.Errorf("invalid catalog for verification locale %s", locale)
		}
		v2 := pack.ExpiryV2
		before, after, found := strings.Cut(v2.Notice, "{duration}")
		if !found || strings.Contains(after, "{duration}") || v2.Minute == "" ||
			v2.Second == "" || v2.Millisecond == "" || v2.Separator == nil || v2.PluralSuffix == nil {
			return expression.Definition{}, fmt.Errorf("locale %s has invalid verification expiry copy", locale)
		}
		for _, scenario := range scenarios {
			msg := pack.Messages[scenario]
			if msg.Subject == "" || msg.Instruction == "" {
				return expression.Definition{}, fmt.Errorf("locale %s lacks verification copy for %s", locale, scenario)
			}
			d.Messages[expression.Key{Locale: locale, Name: scenario}] = map[string]string{
				"Locale": locale, "Subject": msg.Subject, "Instruction": msg.Instruction,
				"ExpiryPrefix": before, "ExpirySuffix": after, "Minute": v2.Minute, "Second": v2.Second,
				"Millisecond": v2.Millisecond, "Separator": *v2.Separator, "PluralSuffix": *v2.PluralSuffix,
			}
		}
	}
	return d, nil
}
