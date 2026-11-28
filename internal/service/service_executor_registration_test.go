package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	coreexecutor "github.com/udit19199/relay/internal/service/executor"
)

type serviceTestCustomExecutor struct{}

func (serviceTestCustomExecutor) Identifier() string {
	return "custom-provider"
}

func (serviceTestCustomExecutor) Execute(context.Context, *coreauth.Auth, coreexecutor.Request, coreexecutor.Options) (coreexecutor.Response, error) {
	return coreexecutor.Response{}, nil
}

func (serviceTestCustomExecutor) ExecuteStream(context.Context, *coreauth.Auth, coreexecutor.Request, coreexecutor.Options) (*coreexecutor.StreamResult, error) {
	return nil, nil
}

func (serviceTestCustomExecutor) Refresh(_ context.Context, auth *coreauth.Auth) (*coreauth.Auth, error) {
	return auth, nil
}

func (serviceTestCustomExecutor) CountTokens(context.Context, *coreauth.Auth, coreexecutor.Request, coreexecutor.Options) (coreexecutor.Response, error) {
	return coreexecutor.Response{}, nil
}

func (serviceTestCustomExecutor) HttpRequest(context.Context, *coreauth.Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}

func TestRegisterAvailableExecutors(t *testing.T) {
	service := &Service{
		cfg:         &config.Config{},
		coreManager: coreauth.NewManager(nil, nil, nil),
	}
	service.registerAvailableExecutors(nil, executorRegistrationOptions{
		includeBaseline: true,
	})

	providers := []string{
		"codex",
		"claude",
		"xai",
		"devin",
		"openai-compatibility",
	}
	for _, provider := range providers {
		resolved, ok := service.coreManager.Executor(provider)
		if !ok || resolved == nil {
			t.Fatalf("expected executor for provider %s after registration", provider)
		}
	}

	// Fork: Google families and Antigravity must not register executors.
	for _, provider := range []string{
		"gemini",
		"gemini-interactions",
		"vertex",
		"aistudio",
		"antigravity",
	} {
		if _, ok := service.coreManager.Executor(provider); ok {
			t.Fatalf("fork: executor for stripped provider %s must not be registered", provider)
		}
	}
}
