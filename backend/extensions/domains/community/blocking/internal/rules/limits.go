package rules

type Action struct {
	Add, Remove, Duplicate, Absent string
	Limit                          int64
}

func ActionFor(kind BlockKind) (Action, bool) {
	switch kind {
	case BlockUser:
		return Action{"屏蔽用户", "取消屏蔽用户", "该用户已经被你屏蔽", "用户未被屏蔽", 500}, true
	case BlockHide:
		return Action{"隐藏用户", "显示用户", "用户已被隐藏", "用户未被隐藏", 500}, true
	case BlockTag:
		return Action{"屏蔽标签", "取消屏蔽标签", "该标签已经被你屏蔽", "标签未被屏蔽", 100}, true
	case BlockKeyword:
		return Action{"屏蔽关键词", "取消屏蔽关键词", "该关键词已经被你屏蔽", "关键词未被屏蔽", 200}, true
	case BlockRegex:
		return Action{"添加正则表达式", "删除正则表达式", "正则表达式已存在", "正则表达式未被屏蔽", 3}, true
	default:
		return Action{}, false
	}
}
