package httpapi

type Input struct {
	Edited   int64    `json:"-"`
	VideoID  *float64 `json:"videoId" validate:"required"`
	Time     *float64 `json:"time" validate:"required"`
	Text     string   `json:"text" validate:"required"`
	Color    string   `json:"color"`
	FontSize string   `json:"fontSize" validate:"oneof=small medium large"`
	Mode     string   `json:"mode" validate:"oneof=ltr rtl top bottom"`
	Rainbow  *bool    `json:"enableRainbow" validate:"required"`
}
