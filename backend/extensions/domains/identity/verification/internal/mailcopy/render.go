package mailcopy

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
)

type Email = api.Email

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

func (c *Catalog) RenderVerificationEmail(clientLanguage, scenario, code string) (Email, error) {
	return c.RenderMail(maillocale.Select(clientLanguage), scenario, code, 0, false)
}

func (c *Catalog) RenderMail(language maillocale.Choice, scenario, code string, ttl time.Duration, effectiveExpiry bool) (Email, error) {
	view, err := c.load()
	if err != nil {
		return Email{}, err
	}
	if !slices.Contains(scenarios[:], scenario) {
		return Email{}, unknownScenario{}
	}
	locale := language.Tag()
	// Only the HTML program needs the verification code.
	subject, err := view.Render(locale, scenario, "subject", nil)
	if err != nil {
		return Email{}, errors.New("verification email subject unavailable")
	}
	program := "html"
	params := map[string]string{"Code": code}
	if effectiveExpiry && ttl != 30*time.Minute {
		if ttl <= 0 {
			return Email{}, errors.New("invalid verification email expiry")
		}
		program = "html-v2"
		params["TTLCount"], params["TTLUnit"], params["TTLPlural"] = expiryQuantity(locale, ttl)
	}
	body, err := view.Render(locale, scenario, program, params)
	if err != nil {
		return Email{}, errors.New("verification email body unavailable")
	}
	return Email{Subject: subject, HTML: body}, nil
}

// A caller-selected scenario outside the owner's catalog is a business rejection.
type unknownScenario struct{}

func (unknownScenario) Error() string          { return "verification email subject unavailable" }
func (unknownScenario) BusinessRejected() bool { return true }
