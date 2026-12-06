package locales

import (
	"embed"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed *.json
var files embed.FS

var catalog = expression.LazyCatalog("moderation", files)

// Catalog returns the moderation domain message catalog.
func Catalog() *expression.Catalog { return catalog }
