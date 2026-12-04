package mailcopy

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type Email = api.Email

const defaultMailTTL = 30 * time.Minute

// Catalog presents exactly one owner's templates, with the same rendering
// implementation in both the assembled release and standalone callers.
type Catalog struct {
	load func() (expression.View, error)
}

// New builds a standalone catalog for a release without a shared renderer.
func New() *Catalog {
	return &Catalog{load: sync.OnceValues(func() (expression.View, error) { return expression.Compile(Resource()) })}
}

// FromView borrows the initialized scope; it never opens the owner files.
func FromView(view expression.View) *Catalog {
	return &Catalog{load: func() (expression.View, error) { return view, nil }}
}

func (c *Catalog) Validate() error {
	_, err := c.load()
	return err
}

func (c *Catalog) RenderVerificationEmail(locale, scenario, code string) (Email, error) {
	return c.RenderMail([]string{locale}, scenario, code, defaultMailTTL)
}

func (c *Catalog) RenderMail(accepted []string, scenario, code string, ttl time.Duration) (Email, error) {
	view, err := c.load()
	if err != nil {
		return Email{}, err
	}
	if !slices.Contains(scenarios[:], scenario) {
		return Email{}, unknownScenario{}
	}
	if ttl <= 0 {
		ttl = defaultMailTTL
	}
	locale := ResolveLocale(accepted)
	subject, err := view.Render(locale, scenario, "subject", nil)
	if err != nil {
		return Email{}, errors.New("verification email subject unavailable")
	}
	count, unit, plural := expiryQuantity(locale, ttl)
	params := map[string]string{
		"Code":      code,
		"TTLCount":  count,
		"TTLUnit":   unit,
		"TTLPlural": plural,
	}
	htmlBody, err := view.Render(locale, scenario, "html", params)
	if err != nil {
		return Email{}, errors.New("verification email body unavailable")
	}
	textBody, err := view.Render(locale, scenario, "text", params)
	if err != nil {
		return Email{}, errors.New("verification email plain-text body unavailable")
	}
	return Email{Subject: subject, Text: textBody, HTML: htmlBody}, nil
}

// A caller-selected scenario outside the owner's catalog is a business rejection.
type unknownScenario struct{}

func (unknownScenario) Error() string          { return "verification email subject unavailable" }
func (unknownScenario) BusinessRejected() bool { return true }
