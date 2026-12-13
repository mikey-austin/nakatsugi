package main

import (
	"context"
	"os"
	"os/exec"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"golang.org/x/sys/unix"
)

func NewHealthChecker(pm *ProcManager, cpSockFd int) error {
	parentSockFds, err := unix.Socketpair(unix.AF_LOCAL, unix.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}

	cmdFactory := func(ctx context.Context) *exec.Cmd {
		// TODO: make this command path configurable
		cmd := exec.CommandContext(ctx, "./../hc/hc")
		hcSock := os.NewFile(uintptr(parentSockFds[1]), "parent")
		cpSock := os.NewFile(uintptr(cpSockFd), "cp")
		cmd.ExtraFiles = []*os.File{hcSock, cpSock}
		return cmd
	}

	// Connection to the child
	childConn, err := ipc.NewConnFromFd(parentSockFds[0])
	if err != nil {
		return err
	}

	var mp ManagedProc = NewChild("hc", childConn, cmdFactory)
	pm.Manage(mp)

	return nil
}

func NewControlPlane(pm *ProcManager, hcSockFd int) error {
	parentSockFds, err := unix.Socketpair(unix.AF_LOCAL, unix.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}

	cmdFactory := func(ctx context.Context) *exec.Cmd {
		// TODO: make this command path configurable
		cmd := exec.CommandContext(ctx, "./../cp/cp")
		parentSock := os.NewFile(uintptr(parentSockFds[1]), "parent")
		hcSock := os.NewFile(uintptr(hcSockFd), "hc")
		cmd.ExtraFiles = []*os.File{parentSock, hcSock}
		return cmd
	}

	// Connection to the child
	childConn, err := ipc.NewConnFromFd(parentSockFds[0])
	if err != nil {
		return err
	}

	var mp ManagedProc = NewChild("cp", childConn, cmdFactory)
	pm.Manage(mp)

	return nil
}
