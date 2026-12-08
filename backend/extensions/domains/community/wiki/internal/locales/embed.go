package locales

import (
	"embed"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed *.json
var files embed.FS

var catalog = expression.LazyCatalog("wiki", files)

// Catalog returns the wiki domain message catalog.
func Catalog() *expression.Catalog { return catalog }
