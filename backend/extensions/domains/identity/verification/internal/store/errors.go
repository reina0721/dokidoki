package store

// MatchError guards calls to error matchers on replaceable provider errors whose
// Error/Is/As methods may panic.
func MatchError(err error, match func(error) bool) (matched bool) {
	if err == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			matched = false
		}
	}()
	return match(err)
}
