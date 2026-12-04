package message

import (
	"errors"
	"strings"
	"unicode/utf8"

	mail "github.com/wneessen/go-mail"
)

func Render(from, to, subject, html string) (*mail.Msg, error) {
	if strings.ContainsAny(from+to+subject, "\r\n") || subject == "" || utf8.RuneCountInString(subject) > 1000 || html == "" {
		return nil, errors.New("invalid message")
	}
	msg := mail.NewMsg(mail.WithNoDefaultUserAgent())
	if err := msg.From(from); err != nil {
		return nil, errors.New("invalid sender")
	}
	if err := msg.To(to); err != nil {
		return nil, errors.New("invalid recipient")
	}
	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextHTML, html)

	return msg, nil
}
