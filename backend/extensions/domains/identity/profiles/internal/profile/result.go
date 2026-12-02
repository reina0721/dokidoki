package profile

// Fields preserves the difference between an omitted field, null and a zero value.
type Fields = map[string]any

type Visibility struct{ Blocked, ByOther, Hidden bool }

type Reply struct {
	Success             bool
	Message             string
	Result              any
	UserSettings        Fields
	TotalCount          *int64
	Exists              *bool
	IsAvailableUsername *bool
	IsBlocked           *bool
	IsBlockedByOther    *bool
	IsHidden            *bool
}
