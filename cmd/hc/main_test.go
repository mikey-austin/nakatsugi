package main

import (
	"net"
	"os"
	"os/exec"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"testing"
)

var generation int32 = 12
var table *ipc.Table = &ipc.Table{
	Name:     "testtable",
	Id:       17,
	Disabled: false,
	Port:     3453,
	Interval: durationpb.New(10 * time.Second),
	Timeout:  durationpb.New(30 * time.Second),
	Hosts: []*ipc.Host{
		{
			Id:     43,
			Addr:   net.ParseIP("10.12.1.1"),
			Retry:  1,
			Parent: 2,
			Prio:   3,
			Ttl:    durationpb.New(62 * time.Second),
		},
	},
	Check: &ipc.Table_HttpCode{
		HttpCode: &ipc.CheckHttpCode{
			Https:    false,
			Hostname: "myhost",
			Path:     "/",
			Code:     200}},
}

func TestShutdown(t *testing.T) {
	hc, parentConn := startHealthCheckProcess(t)
	expectMsg(t, parentConn, ipc.NewHeartBeatMsg(), false)
	sendMsg(t, parentConn, ipc.NewShutdownMsg())
	hc.Wait()
}

func TestConfigReloadHarness(t *testing.T) {
	hc, parentConn := startHealthCheckProcess(t)
	sendMsg(t, parentConn, ipc.NewStartConfigReloadMsg(generation))
	sendMsg(t, parentConn, ipc.NewSetTableMsg(generation, table))
	sendMsg(t, parentConn, ipc.NewPrepareConfigReloadMsg(generation))

	reply := expectMsg(t, parentConn, ipc.NewConfigReloadReadyMsg(generation, true), true)
	if m := reply.GetConfigReloadReadyMsg(); m.Generation != generation || !m.Ready {
		t.Errorf("expected ready reload reply, got %v", m)
	}

	sendMsg(t, parentConn, ipc.NewCommitConfigReloadMsg(generation))
	sendMsg(t, parentConn, ipc.NewShutdownMsg())
	hc.Wait()
}

// Test support routines

func startHealthCheckProcess(t *testing.T) (*exec.Cmd, *ipc.Conn) {
	fds, err := unix.Socketpair(unix.AF_LOCAL, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	cpHcFds, err := unix.Socketpair(unix.AF_LOCAL, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	unix.Close(cpHcFds[0])

	// Child
	hcSock := os.NewFile(uintptr(fds[1]), "parent<->hc")
	cpHcSock := os.NewFile(uintptr(cpHcFds[1]), "cp<->hc")

	hc := exec.Command("./hc")
	hc.ExtraFiles = []*os.File{hcSock, cpHcSock}
	hc.Stderr = os.Stderr
	hc.Stdout = os.Stdout
	hc.Start()

	// Parent
	parentConn, err := ipc.NewConnFromFd(fds[0])
	if err != nil {
		t.Fatal(err)
	}

	return hc, parentConn
}

func expectMsg(t *testing.T, c *ipc.Conn, expected *ipc.IpcMessage, skipHb bool) *ipc.IpcMessage {
	var msg ipc.IpcMessage
	for {
		_, err := c.Recv(&msg)
		if err != nil {
			t.Fatal(err)
		}

		if skipHb && msg.GetHeartBeatMsg() != nil {
			t.Log("skipping heartbeat message...")
			continue
		} else {
			break
		}
	}

	if !proto.Equal(expected, &msg) {
		t.Fatalf("mismatch in received message, expected {%v} got {%v}", expected, &msg)
	}

	return &msg
}

func sendMsg(t *testing.T, c *ipc.Conn, m *ipc.IpcMessage) {
	err := c.Send(m)
	if err != nil {
		t.Fatal(err)
	}
}
