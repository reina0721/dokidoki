package endpoint

import (
	"encoding/json"
	"net/http"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
)

func writeSecret(jsonBody JSON, w http.ResponseWriter, values map[string]json.RawMessage, err error) {
	var response struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Result  struct {
			Envs *map[string]json.RawMessage `json:"envs,omitempty"`
		} `json:"result"`
	}
	if err != nil {
		response.Message = failureText(err)
	} else {
		response.Success = true
		response.Message = "获取预生产环境后端环境变量机密成功"
		response.Result.Envs = &values
	}
	jsonBody.Write(w, response)
}

func failureText(err error) string {
	switch err {
	case read.Environment:
		return "获取预生产环境后端环境变量机密失败，连接的后端并非生产或本地环境"
	case read.Unavailable:
		return "获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage"
	case read.MissingName:
		return "获取预生产环境后端环境变量机密失败，环境变量中未提供机密名"
	case read.InvalidJSON:
		return "获取预生产环境后端环境变量机密时出错，解析 JSON 失败"
	case read.Denied:
		return "获取预生产环境后端环境变量机密失败，用户 Token 校验未通过"
	default:
		return "获取预生产环境后端环境变量机密时出错，获取数据失败"
	}
}
