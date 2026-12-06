package locales

import (
	"embed"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed *.json
var files embed.FS

var catalog = expression.LazyCatalog("topics", files)

// Catalog returns the topics domain message catalog.
func Catalog() *expression.Catalog { return catalog }
