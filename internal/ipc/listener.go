package ipc

import (
	"context"
	"sync/atomic"
)

type Listener struct {
	conns    []*Conn
	handlers []MsgHandler
	stopped  atomic.Bool
	msgs     chan result
}

type result struct {
	msg *IpcMessage
	fds []int
	err error
}

func NewListener(conns ...*Conn) *Listener {
	return &Listener{conns: conns}
}

func (l *Listener) Stop() {
	l.stopped.Store(true)
}

func (l *Listener) AddHandler(h MsgHandler) {
	l.handlers = append(l.handlers, h)
}

func (l *Listener) Listen(ctx context.Context) error {
	if len(l.conns) <= 0 {
		return nil
	}
	l.msgs = make(chan result, len(l.conns))

	for ctx.Err() == nil && !l.stopped.Load() {
		// Poll each connection concurrently
		for _, c := range l.conns {
			go func() {
				var m IpcMessage
				fds, err := c.RecvWithContext(ctx, &m)
				l.msgs <- result{msg: &m, fds: fds, err: err}
			}()
		}

		select {
		case <-ctx.Done():
			return nil
		case res := <-l.msgs:
			if res.err != nil {
				return res.err
			}

			// Invoke each handler sequentially
			for _, h := range l.handlers {
				err := h(ctx, res.msg)
				if err != nil {
					return err
				}
			}
		}
	}

	return nil
}
