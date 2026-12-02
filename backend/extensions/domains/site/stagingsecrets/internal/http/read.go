package endpoint

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
)

// StagingSecrets supplies console-safe errors and reads the staging configuration.
type StagingSecrets interface {
	Availability() error
	Staging(context.Context) (map[string]json.RawMessage, error)
}

type Subject = struct {
	UUID string
	UID  *int64
}
type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type JSON interface {
	Write(http.ResponseWriter, any)
}

func Handler(svc StagingSecrets, auth Guard, jsonBody JSON) http.HandlerFunc {
	// Availability depends only on this instance's deployment configuration.
	var available error
	provider := reflect.ValueOf(svc)
	if !provider.IsValid() || (provider.Kind() == reflect.Pointer && provider.IsNil()) {
		available = errors.New("获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境")
	} else {
		available = svc.Availability()
	}

	reject := func(w http.ResponseWriter) {
		writeSecret(jsonBody, w, nil, errors.New("获取预生产环境后端环境变量机密失败，用户 Token 校验未通过"))
	}
	return auth.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, _ Subject) (func(), bool) {
		if available != nil {
			writeSecret(jsonBody, w, nil, available)
			return nil, false
		}
		return func() { values, err := svc.Staging(r.Context()); writeSecret(jsonBody, w, values, err) }, true
	})
}
