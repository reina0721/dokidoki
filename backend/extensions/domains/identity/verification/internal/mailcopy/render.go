package mailcopy

import (
	"bytes"
	"fmt"
)

type Email struct {
	Subject string
	HTML    string
}

// RenderVerificationEmail renders a verification code exactly as supplied,
// including leading zeroes. Only embedded copy can determine the subject.
func (library *Catalog) RenderVerificationEmail(clientLanguage, scenario, code string) (Email, error) {
	c, err := library.load()
	if err != nil {
		return Email{}, err
	}
	locale := NormalizeLocale(clientLanguage)
	pack := c.packs[locale]
	msg, ok := pack.Messages[scenario]
	if !ok {
		return Email{}, fmt.Errorf("unknown verification email scenario %q", scenario)
	}
	var body bytes.Buffer
	err = c.template.Execute(&body, struct {
		Locale      string
		Instruction string
		Code        string
		Notice      string
	}{locale, msg.Instruction, code, pack.Notice})
	if err != nil {
		return Email{}, err
	}
	return Email{Subject: "DokiDoki · " + msg.Subject, HTML: body.String()}, nil
}
