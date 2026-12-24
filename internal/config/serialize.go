package config

import (
	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/durationpb"
)

func (d *Destination) AsTable(id int, itemId func() int) *ipc.Table {
	ipct := &ipc.Table{
		Name:     d.ToTable.Name,
		Id:       int32(id),
		Disabled: d.ToTable.Disabled,
		Port:     int32(d.Port),
		Timeout:  durationpb.New(d.Timeout),
		Interval: durationpb.New(d.Interval),
	}

	// Check configuration
	if c, ok := d.Check.(*CheckHttpCode); ok {
		ipct.Check = &ipc.Table_HttpCode{
			HttpCode: &ipc.CheckHttpCode{
				Path:     c.Path,
				Hostname: c.Hostname,
				Code:     int32(c.Code),
				Https:    c.Https,
			},
		}
	} else if c, ok := d.Check.(*CheckHttpDigest); ok {
		ipct.Check = &ipc.Table_HttpDigest{
			HttpDigest: &ipc.CheckHttpDigest{
				Path:     c.Path,
				Hostname: c.Hostname,
				Digest:   c.Digest,
				Https:    c.Https,
			},
		}
	}

	// Host configuration
	for _, item := range d.ToTable.Items {
		kind := ipc.AddrKind_IPV4
		if item.Type == IPv6Host {
			kind = ipc.AddrKind_IPV6
		}

		host := &ipc.Host{
			Id:     int32(itemId()),
			Kind:   kind,
			Addr:   item.IP,
			Retry:  int32(item.Retry),
			Parent: int32(item.Parent),
			Prio:   int32(item.Prio),
			Ttl:    durationpb.New(item.TTL),
		}
		ipct.Hosts = append(ipct.Hosts, host)
	}

	return ipct
}
