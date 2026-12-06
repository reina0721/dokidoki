package locales

import (
	"embed"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
)

//go:embed *.json
var files embed.FS

var catalog = expression.LazyCatalog("dataexport", files)

// Catalog returns the dataexport leaf's compiled decentralized locale catalog.
func Catalog() *expression.Catalog { return catalog }
