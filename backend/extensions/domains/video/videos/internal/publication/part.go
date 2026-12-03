package publication

// Part retains the submitted component number and optional hexadecimal storage identifier.
type Part struct {
	ObjectID string
	ID       *float64 `validate:"required"`
	Title    string   `validate:"required"`
	Link     string   `validate:"required"`
}
