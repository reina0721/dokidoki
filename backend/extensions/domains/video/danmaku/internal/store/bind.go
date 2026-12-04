package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func NewPage(conn dbconn.Connection, policy Policy) Page {
	return Page{Legacy: List{DB: conn, Adapter: dbconn.Adapters{}, Policy: policy}}
}
