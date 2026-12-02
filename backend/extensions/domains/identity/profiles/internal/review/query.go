package review

type Query struct {
	Sort        string
	Descending  bool
	Page, Size  int64
	UID         *int64
	PendingOnly bool
	BlockedOnly bool
}
