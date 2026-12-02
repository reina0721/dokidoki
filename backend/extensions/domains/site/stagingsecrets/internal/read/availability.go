package read

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
)

type Secrets struct {
	enabled bool
	name    string
	client  api.Reader
}

func New(env, name string, c api.Reader) *Secrets {
	return &Secrets{enabled: env == "dev" || env == "prod", name: name, client: c}
}

// Availability checks whether this deployment can serve staging secrets.
func (s *Secrets) Availability() error {
	switch {
	case s == nil || !s.enabled:
		return errors.New("获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境")
	case s.client == nil || !s.client.Configured():
		return errors.New("获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage")
	}
	return nil
}
