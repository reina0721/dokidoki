package source

import (
	"github.com/caarlos0/env/v11"
	"maps"
	"strings"
)

// Match the original Windows treatment of exported keys. An explicitly empty
// environment value also overrides the dotenv value of the same key.
func merge(file map[string]string, pairs []string, windows bool) map[string]string {
	if file == nil {
		file = make(map[string]string)
	}
	exported := env.ToMap(pairs)
	if windows {
		for k, v := range exported {
			file[strings.ToUpper(k)] = v
		}
	}
	maps.Copy(file, exported)
	if file["DOKIDOKI_EMAIL_SENDER_ADDRESS"] == "" {
		if sender := deploymentSender(file); sender != "" {
			file["DOKIDOKI_EMAIL_SENDER_ADDRESS"] = sender
		}
	}
	return file
}

func deploymentSender(values map[string]string) string {
	var sender string
	for key, value := range values {
		if value == "" || !strings.HasSuffix(key, "_EMAIL_SENDER_ADDRESS") {
			continue
		}
		if sender != "" && sender != value {
			return ""
		}
		sender = value
	}
	return sender
}
