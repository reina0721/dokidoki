package editions_test

import (
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"testing"
)

func TestSignalPrivateWorkerConsole(t *testing.T) { testcheckout.SignalConsoleChild(t) }
