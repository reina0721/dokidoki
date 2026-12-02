package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
)

type reason string

const (
	Environment reason = "获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境"
	unavailable reason = "获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage"
	missingName reason = "获取预生产环境后端环境变量机密失败，环境变量中未提供机密名"
	fetchFailed reason = "获取预生产环境后端环境变量机密时出错，获取数据失败"
	invalidJSON reason = "获取预生产环境后端环境变量机密时出错，解析 JSON 失败"
	Token       reason = "获取预生产环境后端环境变量机密失败，用户 Token 校验未通过"
)

func (r reason) Error() string { return string(r) }

// Message projects only leaf-owned failures. An alternative provider's error
// may carry a credential or private value even when it accompanies a result.
func Message(err error) string {
	if r, ok := err.(reason); ok {
		switch r {
		case Environment, unavailable, missingName, invalidJSON, Token:
			return string(r)
		}
	}
	return string(fetchFailed)
}

type stoppedRead struct{ cause error }

func (stoppedRead) Error() string   { return string(fetchFailed) }
func (e stoppedRead) Unwrap() error { return e.cause }

func upstreamFailure(err error) error {
	switch {
	case fault.Is(err, context.Canceled):
		return stoppedRead{context.Canceled}
	case fault.Is(err, context.DeadlineExceeded):
		return stoppedRead{context.DeadlineExceeded}
	}
	return fetchFailed
}
