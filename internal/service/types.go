package service

import (
	"context"
	"fmt"

	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	"github.com/udit19199/relay/internal/watcher"
)

type TokenClientProvider interface {
	Load(ctx context.Context, cfg *config.Config) (*TokenClientResult, error)
}

type TokenClientResult struct {
	SuccessfulAuthed int
}

type APIKeyClientProvider interface {
	Load(ctx context.Context, cfg *config.Config) (*APIKeyClientResult, error)
}

type APIKeyClientResult struct {
}

type WatcherFactory func(configPath, authDir string, reload func(*config.Config)) (*WatcherWrapper, error)

type WatcherWrapper struct {
	start func(ctx context.Context) error
	stop  func() error

	setConfig                    func(cfg *config.Config)
	snapshotAuths                func() []*coreauth.Auth
	snapshotAuthFile             func(path string) ([]*coreauth.Auth, error)
	setUpdateQueue               func(queue chan<- watcher.AuthUpdate)
	dispatchRuntimeUpdate        func(update watcher.AuthUpdate) bool
	dispatchPersistedAuth        func(update watcher.AuthUpdate) bool
	dispatchPersistedAuthWithRev func(update *watcher.AuthUpdate) (bool, uint64)
	rereadDiscardedFileSnapshot  func(auth *coreauth.Auth)
	reloadConfigIfChanged        func()
}

func (w *WatcherWrapper) Start(ctx context.Context) error {
	if w == nil || w.start == nil {
		return nil
	}
	return w.start(ctx)
}

func (w *WatcherWrapper) Stop() error {
	if w == nil || w.stop == nil {
		return nil
	}
	return w.stop()
}

func (w *WatcherWrapper) SetConfig(cfg *config.Config) {
	if w == nil || w.setConfig == nil {
		return
	}
	w.setConfig(cfg)
}

func (w *WatcherWrapper) ReloadConfigIfChanged() bool {
	if w == nil || w.reloadConfigIfChanged == nil {
		return false
	}
	w.reloadConfigIfChanged()
	return true
}

func (w *WatcherWrapper) DispatchPersistedAuthUpdateWithRevision(update *watcher.AuthUpdate) (bool, uint64) {
	if w == nil {
		return false, 0
	}
	if w.dispatchPersistedAuthWithRev != nil {
		return w.dispatchPersistedAuthWithRev(update)
	}
	if w.dispatchPersistedAuth != nil && update != nil {
		ok := w.dispatchPersistedAuth(*update)
		return ok, update.Revision()
	}
	return false, 0
}

func (w *WatcherWrapper) SnapshotAuthFile(path string) ([]*coreauth.Auth, error) {
	if w == nil || w.snapshotAuthFile == nil {
		return nil, fmt.Errorf("file auth snapshot is unavailable")
	}
	return w.snapshotAuthFile(path)
}

func (w *WatcherWrapper) RereadDiscardedFileSnapshot(auth *coreauth.Auth) {
	if w == nil || w.rereadDiscardedFileSnapshot == nil {
		return
	}
	w.rereadDiscardedFileSnapshot(auth)
}

func (w *WatcherWrapper) SetAuthUpdateQueue(queue chan<- watcher.AuthUpdate) {
	if w == nil || w.setUpdateQueue == nil {
		return
	}
	w.setUpdateQueue(queue)
}
