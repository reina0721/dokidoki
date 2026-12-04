package compat_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestSignalPrivateWorkerConsole(t *testing.T) { testcheckout.SignalConsoleChild(t) }
