package publication

// Part retains the submitted component number and optional hexadecimal storage identifier.
type Part struct {
	ObjectID string   `json:"_id"`
	ID       *float64 `json:"id" validate:"required"`
	Title    string   `json:"videoPartTitle" validate:"required"`
	Link     string   `json:"link" validate:"required"`
}
