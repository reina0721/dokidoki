// Package contentfilter provides a lock-free Aho-Corasick sensitive-word engine
// with Unicode/Traditional-Chinese/separator evasion normalization and atomic hot reload.
package contentfilter

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/platform/contentfilter/internal/engine"
)

type EngineOutputs struct {
	Checker  port.Checker
	Reloader port.Reloader
}

func BindEngine() (result EngineOutputs, err error) {
	eng := engine.New()
	return EngineOutputs{
		Checker:  eng,
		Reloader: eng,
	}, nil
}
