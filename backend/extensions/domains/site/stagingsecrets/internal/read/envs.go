package read

import (
	"context"
	"encoding/json"
	"errors"
)

// Staging reads the configured JSON object. Returned errors are suitable for the
// console and never contain SDK errors, credentials, or contents of the secret.
func (s *Secrets) Staging(ctx context.Context) (map[string]json.RawMessage, error) {
	if err := s.Availability(); err != nil {
		return nil, err
	}
	if s.name == "" {
		return nil, errors.New("获取预生产环境后端环境变量机密失败，环境变量中未提供机密名")
	}
	raw, present, err := s.client.GetString(ctx, s.name)
	if err != nil {
		return nil, errors.New("获取预生产环境后端环境变量机密时出错，获取数据失败")
	}
	var values map[string]json.RawMessage
	if !present || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return nil, errors.New("获取预生产环境后端环境变量机密时出错，解析 JSON 失败")
	}
	return values, nil
}
