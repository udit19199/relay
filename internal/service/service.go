package service

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/udit19199/relay/internal/access"
	"github.com/udit19199/relay/internal/api"
	authlogin "github.com/udit19199/relay/internal/auth/login"
	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	"github.com/udit19199/relay/internal/watcher"
)

type Service struct {
	cfg *config.Config

	cfgMu sync.RWMutex

	configUpdateMu sync.Mutex

	configRuntimeMu        sync.Mutex
	executorRegistrationMu sync.Mutex
	authUpdateMu           sync.Mutex
	authRevisions          map[string]uint64
	authRegWaitMu          sync.Mutex
	authRegWaiters         map[string]chan struct{}
	configSequence         uint64
	appliedRoutingState    *routingRuntimeState

	proxyPoolPublisher uint64

	configPath string

	tokenProvider TokenClientProvider

	apiKeyProvider APIKeyClientProvider

	watcherFactory WatcherFactory

	hooks Hooks

	serverOptions []api.ServerOption

	server *api.Server

	pprofServer *pprofServer

	kvStoreManaged atomic.Bool

	serverErr chan error

	watcher *WatcherWrapper

	watcherCancel context.CancelFunc

	authUpdates chan watcher.AuthUpdate

	authQueueStop context.CancelFunc

	authManager *authlogin.Manager

	accessManager *access.Manager

	coreManager *coreauth.Manager

	cooldownStateStore coreauth.CooldownStateStore

	shutdownOnce sync.Once

	runCancelMu                  sync.Mutex
	runCancel                    context.CancelFunc
	applyPprofConfigContextFn    func(context.Context, *config.Config) bool
	updateServerClientsContextFn func(context.Context, *config.Config) bool
}

func (s *Service) SetResultPolicy(policy coreauth.ResultPolicy) {
	if s == nil || s.coreManager == nil {
		return
	}
	s.coreManager.SetResultPolicy(policy)
}

func (s *Service) ResultPolicy() coreauth.ResultPolicy {
	if s == nil || s.coreManager == nil {
		return nil
	}
	return s.coreManager.ResultPolicy()
}
