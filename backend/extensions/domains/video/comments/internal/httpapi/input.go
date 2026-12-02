package httpapi

type Input struct {
	VideoID *float64 `json:"videoId" validate:"required"`
	Text    string   `json:"text" validate:"required"`
	ID      string   `json:"id"`
	Route   string   `json:"commentRoute" validate:"required"`
}
