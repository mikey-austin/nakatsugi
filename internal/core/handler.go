package core

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/mikey-austin/nakatsugi/internal/ipc"
)

type StateChangeHandler struct {
	mu         sync.Mutex
	state      *State
	staged     *StateBuilder
	router     *ipc.MsgRouter
	sendRldRdy SendConfigReloadReady
	commitStCh CommitStateChange
}

type SendConfigReloadReady func(generation int32, ready bool)
type CommitStateChange func(newState *State)

func NewStateChangeHandler(scrr SendConfigReloadReady, css CommitStateChange) *StateChangeHandler {
	router := ipc.NewMsgRouter()
	s := &StateChangeHandler{router: router, sendRldRdy: scrr, commitStCh: css}

	// Set all routes to manage a reload spread over multiple IPC messages
	router.Register(s.startConfigReload, ipc.START_CONFIG_RELOAD_MSG)
	router.Register(s.setTable, ipc.SET_TABLE_MSG)
	router.Register(s.prepareConfigReload, ipc.PREPARE_CONFIG_RELOAD_MSG)
	router.Register(s.commitConfigReload, ipc.COMMIT_CONFIG_RELOAD_MSG)
	router.Register(s.abortConfigReload, ipc.ABORT_CONFIG_RELOAD_MSG)

	return s
}

func (s *StateChangeHandler) Install(listener *ipc.Listener) {
	listener.AddHandler(s.Handle)
}

func (s *StateChangeHandler) ResetState(state *State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = state
	s.staged = nil
}

func (s *StateChangeHandler) Handle(ctx context.Context, msg *ipc.IpcMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.router.Handle(ctx, msg)
}

// All these internal handlers are invoked with the lock held

func (s *StateChangeHandler) startConfigReload(ctx context.Context, msg *ipc.IpcMessage) error {
	nextGen := int(msg.GetStartConfigReloadMsg().Generation)
	if s.staged != nil {
		slog.Warn("config reload already staged", "gen", s.staged.Generation())
	} else if s.state != nil && nextGen != (s.state.Generation()+1) {
		slog.Warn("proposed generation not sequential",
			"gen", s.state.Generation(),
			"proposed", nextGen)
	} else {
		slog.Info("staged config reload", "gen", nextGen)
		s.staged = NewStateBuilder(nextGen)
	}

	return nil
}

func (s *StateChangeHandler) setTable(ctx context.Context, msg *ipc.IpcMessage) error {
	if err := s.validate(msg.GetSetTableMsg().Generation); err != nil {
		return err
	}

	if err := s.staged.FromSetTableMsg(msg.GetSetTableMsg()); err != nil {
		return err
	}

	return nil
}

func (s *StateChangeHandler) prepareConfigReload(ctx context.Context, msg *ipc.IpcMessage) error {
	if err := s.validate(msg.GetPrepareConfigReloadMsg().Generation); err != nil {
		return err
	}

	nextGen := msg.GetPrepareConfigReloadMsg().Generation
	if s.staged.State().Generation() == int(nextGen) {
		s.sendRldRdy(nextGen, true)
	} else {
		s.sendRldRdy(nextGen, false)
	}

	return nil
}

func (s *StateChangeHandler) abortConfigReload(ctx context.Context, msg *ipc.IpcMessage) error {
	if err := s.validate(msg.GetAbortConfigReloadMsg().Generation); err != nil {
		return err
	}
	s.staged = nil
	return nil
}

func (s *StateChangeHandler) commitConfigReload(ctx context.Context, msg *ipc.IpcMessage) error {
	nextState := s.staged.State()
	s.staged = nil
	s.state = nextState
	s.commitStCh(nextState)

	return nil
}

func (s *StateChangeHandler) validate(generation int32) error {
	if s.staged == nil {
		return fmt.Errorf("currently no changes staged")
	}

	if s.state != nil && int(generation) != (s.state.Generation()+1) {
		return fmt.Errorf("proposed generation (%d) not sequential; currently %d",
			generation, s.state.Generation())
	}

	return nil
}
