package config

import (
	"context"
	"log/slog"
	"net"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
	"google.golang.org/protobuf/types/known/durationpb"
)

func (c *Config) Reload(generation int32, send func(*ipc.IpcMessage), resolver *net.Resolver) {
	send(ipc.NewStartConfigReloadMsg(generation))

	tableId, hostId := 0, 0
	for _, redirect := range c.Redirects {
		for _, f := range redirect.Forwards {
			tableId++
			table := f.AsTable(tableId, func() int { hostId++; return hostId }, resolver)
			send(ipc.NewSetTableMsg(generation, table))
		}

		for _, r := range redirect.Routes {
			tableId++
			table := r.AsTable(tableId, func() int { hostId++; return hostId }, resolver)
			send(ipc.NewSetTableMsg(generation, table))
		}
	}

	// TODO: process any abort messages to terminate this reload

	send(ipc.NewCommitConfigReloadMsg(generation))
}

func (d *Destination) AsTable(id int, itemId func() int, resolver *net.Resolver) *ipc.Table {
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
		var addr net.IP
		var kind ipc.AddrKind

		switch item.Type {
		case IPv4Host:
			addr = item.IP
			kind = ipc.AddrKind_IPV4
		case IPv6Host:
			addr = item.IP
			kind = ipc.AddrKind_IPV6
		case Hostname:
			// Loop through and choose the first resolvable ip address
			for _, proto := range []struct {
				p string
				k ipc.AddrKind
			}{{p: "ip4", k: ipc.AddrKind_IPV4}, {p: "ip6", k: ipc.AddrKind_IPV6}} {
				ips, err := resolver.LookupIP(context.TODO(), proto.p, item.Hostname)
				if err != nil {
					slog.Error(
						"could not resolve host", "err", err, "proto", proto.p,
						"hostname", item.Hostname)
				}

				if len(ips) > 0 {
					addr = ips[0]
					kind = proto.k
					break
				}
			}
		}

		if len(addr) <= 0 {
			slog.Error("ignoring host with no address", "item", item)
			continue
		}

		host := &ipc.Host{
			Id:     int32(itemId()),
			Kind:   kind,
			Addr:   addr,
			Retry:  int32(item.Retry),
			Parent: int32(item.Parent),
			Prio:   int32(item.Prio),
			Ttl:    durationpb.New(item.TTL),
		}
		ipct.Hosts = append(ipct.Hosts, host)
	}

	return ipct
}
