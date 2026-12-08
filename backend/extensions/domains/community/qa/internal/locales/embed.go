package locales

import (
	"embed"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed *.json
var files embed.FS

var catalog = expression.LazyCatalog("qa", files)

// Catalog returns the qa domain message catalog.
func Catalog() *expression.Catalog { return catalog }
