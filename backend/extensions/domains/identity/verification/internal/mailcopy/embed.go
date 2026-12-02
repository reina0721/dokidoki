package mailcopy

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"sync"
)

//go:embed locales/*.json verification.html
var assets embed.FS

type message struct {
	Subject     string `json:"subject"`
	Instruction string `json:"instruction"`
}

type languagePack struct {
	Notice   string             `json:"notice"`
	Messages map[string]message `json:"messages"`
}

type catalog struct {
	packs    map[string]languagePack
	template *template.Template
}

var locales = [...]string{"en", "zh-Hans-CN", "zh-Hant-TW", "ja", "ko", "vi", "id", "fr", "yue"}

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

type Catalog struct{ load func() (*catalog, error) }

func New() *Catalog { return &Catalog{load: sync.OnceValues(readCatalog)} }
func readCatalog() (*catalog, error) {
	tmpl, err := template.ParseFS(assets, "verification.html")
	if err != nil {
		return nil, err
	}
	c := &catalog{packs: make(map[string]languagePack, len(locales)), template: tmpl}
	for _, locale := range locales {
		data, err := assets.ReadFile("locales/" + locale + ".json")
		if err != nil {
			return nil, err
		}
		var pack languagePack
		if err := json.Unmarshal(data, &pack); err != nil {
			return nil, fmt.Errorf("load locale %s: %w", locale, err)
		}
		if pack.Notice == "" {
			return nil, fmt.Errorf("locale %s has no verification notice", locale)
		}
		for _, scenario := range scenarios {
			msg := pack.Messages[scenario]
			if msg.Subject == "" || msg.Instruction == "" {
				return nil, fmt.Errorf("locale %s lacks verification copy for %s", locale, scenario)
			}
		}
		c.packs[locale] = pack
	}
	return c, nil
}

// Validate loads the embedded template and checks the nine supported languages.
func (c *Catalog) Validate() error {
	_, err := c.load()
	return err
}
