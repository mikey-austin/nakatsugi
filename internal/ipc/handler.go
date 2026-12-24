package ipc

import (
	"context"
	"errors"
	"fmt"
)

type MsgHandler func(ctx context.Context, msg *IpcMessage) error

type HandlerType int

const (
	UNKNOWN_MSG HandlerType = iota
	SHUTDOWN_MSG
	START_CONFIG_RELOAD_MSG
	SET_TABLE_MSG
	PREPARE_CONFIG_RELOAD_MSG
	ABORT_CONFIG_RELOAD_MSG
	COMMIT_CONFIG_RELOAD_MSG
	HOST_CHECK_RESULT_MSG
)

type MsgRouter struct {
	handlers map[HandlerType][]MsgHandler
}

func NewMsgRouter() *MsgRouter {
	return &MsgRouter{
		handlers: make(map[HandlerType][]MsgHandler),
	}
}

func (r *MsgRouter) Install(listener *Listener) {
	listener.AddHandler(r.Handle)
}

func (r *MsgRouter) Register(h MsgHandler, types ...HandlerType) {
	for _, t := range types {
		r.handlers[t] = append(r.handlers[t], h)
	}
}

func (r *MsgRouter) Handle(ctx context.Context, msg *IpcMessage) error {
	t := msgToHandlerType(msg)
	if t == UNKNOWN_MSG {
		return fmt.Errorf("unknown ipc message of type %T", msg)
	}

	handlers, ok := r.handlers[t]
	if !ok {
		// No registered handlers for this type, nothing to do
		return nil
	}

	var errs []error
	for _, h := range handlers {
		err := h(ctx, msg)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 1 {
		return errors.Join(errs...)
	}

	return nil
}

func msgToHandlerType(msg *IpcMessage) HandlerType {
	if msg == nil {
		return UNKNOWN_MSG
	}

	switch {
	case msg.GetShutdownMsg() != nil:
		return SHUTDOWN_MSG
	case msg.GetStartConfigReloadMsg() != nil:
		return START_CONFIG_RELOAD_MSG
	case msg.GetSetTableMsg() != nil:
		return SET_TABLE_MSG
	case msg.GetPrepareConfigReloadMsg() != nil:
		return PREPARE_CONFIG_RELOAD_MSG
	case msg.GetAbortConfigReloadMsg() != nil:
		return ABORT_CONFIG_RELOAD_MSG
	case msg.GetCommitConfigReloadMsg() != nil:
		return COMMIT_CONFIG_RELOAD_MSG
	case msg.GetHostCheckResultMsg() != nil:
		return HOST_CHECK_RESULT_MSG
	default:
		return UNKNOWN_MSG
	}
}
