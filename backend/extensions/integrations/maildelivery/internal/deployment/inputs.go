package deployment

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"strconv"
)

func Read(s config.Section) (config.Values, map[string]string, error) {
	values := config.Values{}
	fields := map[string]string{}
	for _, k := range []string{"EMAIL_DELIVERY_DEPENDENCY_POLICY"} {
		if v, ok := s.Lookup(k); ok {
			values[k] = v
		}
	}
	if v, ok := s.Lookup("PREVIOUS_EMAIL_DELIVERY_DEPENDENCY_POLICY"); ok {
		values["DEPENDENCY_SMTP_POLICY"] = v
	}
	fields["DEPENDENCY_SMTP_POLICY"] = "PREVIOUS_EMAIL_DELIVERY_DEPENDENCY_POLICY"
	if v, ok := s.Lookup("PREVIOUS_MAIL_FROM_ADDRESS"); ok {
		values["DOKIDOKI_EMAIL_SENDER_ADDRESS"] = v
	}
	fields["DOKIDOKI_EMAIL_SENDER_ADDRESS"] = "PREVIOUS_MAIL_FROM_ADDRESS"
	if v, ok := s.Lookup("PREVIOUS_MAIL_FROM_SUFFIX"); ok {
		values["*_EMAIL_SENDER_ADDRESS"] = v
	}
	fields["*_EMAIL_SENDER_ADDRESS"] = "PREVIOUS_MAIL_FROM_SUFFIX"
	entries := []struct {
		key, native string
		equal       func(string, string) bool
	}{{"MAIL_DELIVERY_HOST", "SMTP_ENDPOINT", nil}, {"MAIL_DELIVERY_PORT", "SMTP_PORT", samePort}, {"MAIL_DELIVERY_USER", "SMTP_USER_NAME", nil}, {"MAIL_DELIVERY_PASSWORD", "SMTP_PASSWORD", nil}}
	modern := false
	for _, entry := range entries {
		if _, ok := s.Lookup(entry.key); ok {
			modern = true
			break
		}
	}
	for _, entry := range entries {
		previous := "PREVIOUS_" + entry.key
		v, source, ok, err := config.Alias(s, entry.key, previous, entry.equal)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			values[entry.native] = v
		} else if !modern {
			source = previous
		}
		fields[entry.native] = source
	}

	from := values["DOKIDOKI_EMAIL_SENDER_ADDRESS"]
	if from == "" {
		from = values["*_EMAIL_SENDER_ADDRESS"]
	}
	if fresh, ok := s.Lookup("MAIL_FROM_ADDRESS"); ok {
		if from != "" && fresh != from {
			return nil, nil, &config.FieldError{Field: "MAIL_FROM_ADDRESS"}
		}
		values["DOKIDOKI_EMAIL_SENDER_ADDRESS"] = fresh
		delete(values, "*_EMAIL_SENDER_ADDRESS")
	}
	return values, fields, nil
}

func samePort(a, b string) bool {
	x, e := strconv.Atoi(a)
	y, f := strconv.Atoi(b)
	return e == nil && f == nil && x == y
}
