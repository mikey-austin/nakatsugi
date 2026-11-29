package main

import (
	"os"
	"os/exec"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"golang.org/x/sys/unix"

	"testing"
)

func TestShutdown(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_LOCAL, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Child
	hcSock := os.NewFile(uintptr(fds[1]), "parent<->hc")

	hc := exec.Command("./hc")
	hc.ExtraFiles = []*os.File{hcSock}
	hc.Stderr = os.Stderr
	hc.Stdout = os.Stdout
	hc.Start()

	// Parent
	parentConn, err := ipc.NewConnFromFd(fds[0])
	if err != nil {
		t.Fatal(err)
	}

	shutdownMsg := ipc.IpcMessage{
		Payload: &ipc.IpcMessage_ShutdownMsg{
			ShutdownMsg: &ipc.ShutdownMessage{}}}
	err = parentConn.Send(&shutdownMsg)
	if err != nil {
		t.Fatal(err)
	}

	hc.Wait()
}
