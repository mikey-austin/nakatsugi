package health

import (
	"context"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

const (
	// Both digests for "test"
	testMd5       = "098f6bcd4621d373cade4e832627b4f6"
	testSha1      = "a94a8fe5ccb19ba61c4c0873d391e987982fbbd3"
	invalidDigest = "deadbeef"
)

func TestHttpChecker(t *testing.T) {
	server, client, addr, port := newTestServer()
	defer server.Close()
	cases := []struct {
		tbl *core.Table
		h bool
		t bool
	}{
		{tbl: codeCheck(addr, port, 200, "/health1"), h: true, t: false},
		{tbl: codeCheck(addr, port, 200, "/health2"), h: false, t: false},
		{tbl: codeCheck(addr, port, 200, "/timeout"), h: false, t: true},
		{tbl: digestCheck(addr, port, testMd5, "/timeout"), h: false, t: true},
		{tbl: digestCheck(addr, port, testMd5, "/health1"), h: true, t: false},
		{tbl: digestCheck(addr, port, testSha1, "/health1"), h: true, t: false},
		{tbl: digestCheck(addr, port, testSha1, "/timeout"), h: false, t: true},
		{tbl: digestCheck(addr, port, testMd5, "/health2"), h: false, t: false},
		{tbl: digestCheck(addr, port, testSha1, "/health2"), h: false, t: false},
	}

	for i, c := range cases {
		httpHost, _ := newHttpHost(cases[i].tbl)
		timeout, _ := time.ParseDuration("20ms")
		httpChecker := newHttpChecker(client, timeout, port, httpHost)

		res := httpChecker.CheckHealth(context.TODO(), addr)
		if c.h != res.IsHealthy() {
			t.Errorf("TestHttpChecker[%d]: Expected %v check result, got %v", i, c.h, res)
		}

		if c.t != res.IsTimedOut() {
			t.Errorf("TestHttpChecker[%d]: Expected timed out as %v, got %v", i, c.t, res.IsTimedOut())
		}
	}
}

func TestInvalidDigest(t *testing.T) {
	server, _, addr, port := newTestServer()
	defer server.Close()
	_, err := newHttpHost(digestCheck(addr, port, invalidDigest, "/"))
	if err == nil {
		t.Errorf("expected error during construction with an invalid expected digest")
	}
}

// Test data below

func codeCheck(addr net.IP, port uint16, code int, path string) *core.Table {
	var table *ipc.Table = &ipc.Table{
		Name:  "t1",
		Id:    1,
		Port:  int32(port),
		Hosts: []*ipc.Host{{Addr: addr}},
		Check: &ipc.Table_HttpCode{
			HttpCode: &ipc.CheckHttpCode{Path: path, Code: int32(code)}},
	}

	sb := core.NewStateBuilder(0)
	sb.FromSetTableMsg(&ipc.SetTableMessage{Table: table})
	return sb.State().TableById(1)
}

func digestCheck(addr net.IP, port uint16, digest string, path string) *core.Table {
	expected, _ := hex.DecodeString(digest)
	var table *ipc.Table = &ipc.Table{
		Name:  "t1",
		Id:    1,
		Port:  int32(port),
		Hosts: []*ipc.Host{{Addr: addr}},
		Check: &ipc.Table_HttpDigest{
			HttpDigest: &ipc.CheckHttpDigest{Path: path, Digest: expected}},
	}

	sb := core.NewStateBuilder(0)
	sb.FromSetTableMsg(&ipc.SetTableMessage{Table: table})
	return sb.State().TableById(1)
}

func newTestServer() (*httptest.Server, *http.Client, net.IP, uint16) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health1":
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("test"))
			case "/health2":
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte("other stuff"))
			case "/timeout":
				<-r.Context().Done() // block until client disconnects
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("other stuff"))
			}
		}))

	client := server.Client()
	url, _ := url.Parse(server.URL)
	addr := net.ParseIP("127.0.0.1")
	port, _ := strconv.ParseUint(url.Port(), 10, 16)

	return server, client, addr, uint16(port)
}
