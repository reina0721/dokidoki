package testcheckout

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// ConfigureInterrupt gives the child a private console for targeted shutdown.
func ConfigureInterrupt(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
}

const consoleTarget = "DOKIDOKI_TEST_COMMAND_CONSOLE_PID"

// Interrupt sends CTRL_C through a bounded helper process. Each Windows test
// binary using this function provides TestSignalPrivateWorkerConsole, which
// calls SignalConsoleChild(t). This keeps console changes out of the test runner.
func Interrupt(cmd *exec.Cmd) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, exe, "-test.run=^TestSignalPrivateWorkerConsole$")
	child.Env = append(RuntimeEnv(), consoleTarget+"="+strconv.Itoa(cmd.Process.Pid))
	return child.Run()
}

// Only the helper process attaches to the fixture console. The parent test
// runner keeps its original console and cannot receive the fixture's CTRL_C.
func SignalConsoleChild(t *testing.T) {
	target, present := os.LookupEnv(consoleTarget)
	if !present {
		return
	}
	pid, err := strconv.ParseUint(target, 10, 32)
	if err != nil || pid == 0 {
		t.Fatal("invalid worker PID")
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	kernel.NewProc("FreeConsole").Call()
	if ok, _, err := kernel.NewProc("AttachConsole").Call(uintptr(pid)); ok == 0 {
		t.Fatal(err)
	}
	if ok, _, err := kernel.NewProc("SetConsoleCtrlHandler").Call(0, 1); ok == 0 {
		t.Fatal(err)
	}
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0); err != nil {
		t.Fatal(err)
	}
}
