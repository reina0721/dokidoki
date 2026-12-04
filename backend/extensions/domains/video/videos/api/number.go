package api

const MaxVideoNumber int64 = 1<<53 - 1

func AllocatableVideoNumber(id int64) bool {
	if id < 1 || id > MaxVideoNumber {
		return false
	}
	switch id {
	case 9, 42, 233, 404, 2233, 10388, 10492, 114514:
		return false
	}
	return true
}
