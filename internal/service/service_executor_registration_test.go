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
	}
	for _, provider := range providers {
		resolved, ok := service.coreManager.Executor(provider)
		if !ok || resolved == nil {
			t.Fatalf("expected executor for provider %s after registration", provider)
		}
	}
	if _, ok := service.coreManager.Executor("openai-compatibility"); ok {
		t.Fatal("baseline registration must not create a bare openai-compatibility executor")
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

func TestRegisterExecutorForAuthOpenCodeGoAndEmptyProvider(t *testing.T) {
	service := &Service{
		cfg:         &config.Config{},
		coreManager: coreauth.NewManager(nil, nil, nil),
	}
	service.registerExecutorForAuth(&coreauth.Auth{ID: "empty", Provider: ""}, false)
	if _, ok := service.coreManager.Executor("openai-compatibility"); ok {
		t.Fatal("empty provider fell back to bare openai-compatibility executor")
	}
	service.registerExecutorForAuth(&coreauth.Auth{ID: "opencode-go", Provider: "opencode-go"}, false)
	resolved, ok := service.coreManager.Executor("opencode-go")
	if !ok || resolved == nil {
		t.Fatal("opencode-go executor was not registered")
	}
	if resolved.Identifier() != "opencode-go" {
		t.Fatalf("opencode-go executor identifier = %q", resolved.Identifier())
	}
}
