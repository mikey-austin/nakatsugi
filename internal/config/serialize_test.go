package config

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestTableSerialization(t *testing.T) {
	c := `
table <t1> {
    10.10.1.1 ip ttl 12 parent 5 priority 23 retry 3,
    10.23.4.1 parent 7 ip ttl 21 retry 5 priority 27,
    ::ffff:c000:0280 ip ttl 34 parent 8 retry 8 priority 34
}

redirect "r1" {
    listen on 10.23.1.2 port 555
    forward to <t1> port 777 \
        check http "/" host example.com code 200 \
        mode hash "myhashvalue" \
        interval 10 \
        timeout 25
}
`
	config, _, error := NewConfigFromReader(strings.NewReader(c))
	if error != nil {
		t.Errorf("could not load config: %v", error)
	}

	r1 := config.Redirects["r1"]
	if r1 == nil {
		t.Errorf("expected a redirect")
	}

	if len(r1.Forwards) != 1 {
		t.Error("expected a forward")
	}

	itemId := 0
	got := r1.Forwards[0].AsTable(
		10, func() int { itemId++; return itemId }, net.DefaultResolver)

	var expected *ipc.Table = &ipc.Table{
		Name:     "t1",
		Id:       10,
		Disabled: false,
		Port:     777,
		Interval: durationpb.New(10 * time.Second),
		Timeout:  durationpb.New(25 * time.Millisecond),
		Hosts: []*ipc.Host{
			{
				Id:     1,
				Addr:   net.ParseIP("10.10.1.1"),
				Kind:   ipc.AddrKind_IPV4,
				Retry:  3,
				Parent: 5,
				Prio:   23,
				Ttl:    durationpb.New(12 * time.Second),
			},
			{
				Id:     2,
				Addr:   net.ParseIP("10.23.4.1"),
				Kind:   ipc.AddrKind_IPV4,
				Retry:  5,
				Parent: 7,
				Prio:   27,
				Ttl:    durationpb.New(21 * time.Second),
			},
			{
				Id:     3,
				Addr:   net.ParseIP("::ffff:c000:0280"),
				Kind:   ipc.AddrKind_IPV6,
				Retry:  8,
				Parent: 8,
				Prio:   34,
				Ttl:    durationpb.New(34 * time.Second),
			},
		},
		Check: &ipc.Table_HttpCode{
			HttpCode: &ipc.CheckHttpCode{
				Https:    false,
				Hostname: "example.com",
				Path:     "/",
				Code:     200}},
	}

	if !proto.Equal(expected, got) {
		t.Errorf("expected {%v} but got {%v}", expected, got)
	}
}
