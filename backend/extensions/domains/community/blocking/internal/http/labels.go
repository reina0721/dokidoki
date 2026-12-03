package http

import "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"

type Action struct {
	Add, Remove, Duplicate, Absent string
}

func actionFor(kind rules.BlockKind) (Action, bool) {
	switch kind {
	case rules.BlockUser:
		return Action{"屏蔽用户", "取消屏蔽用户", "该用户已经被你屏蔽", "用户未被屏蔽"}, true
	case rules.BlockHide:
		return Action{"隐藏用户", "显示用户", "用户已被隐藏", "用户未被隐藏"}, true
	case rules.BlockTag:
		return Action{"屏蔽标签", "取消屏蔽标签", "该标签已经被你屏蔽", "标签未被屏蔽"}, true
	case rules.BlockKeyword:
		return Action{"屏蔽关键词", "取消屏蔽关键词", "该关键词已经被你屏蔽", "关键词未被屏蔽"}, true
	case rules.BlockRegex:
		return Action{"添加正则表达式", "删除正则表达式", "正则表达式已存在", "正则表达式未被屏蔽"}, true
	default:
		return Action{}, false
	}
}
