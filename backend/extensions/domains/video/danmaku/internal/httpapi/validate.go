package httpapi

type Validator interface {
	ValidDTO(any, ...string) bool
	ValidHexColor(string) bool
}

func ValidDanmaku(v Validator, in Input) bool {
	return v.ValidDTO(in) && *in.VideoID != 0 && v.ValidHexColor("#"+in.Color)
}
