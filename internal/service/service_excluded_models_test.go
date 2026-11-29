package service

import (
	"context"
	"testing"

	internalregistry "github.com/udit19199/relay/internal/registry"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func TestRegisterModelsForAuth_DevinSWE16SlowIncluded(t *testing.T) {
	service := &Service{}
	auth := &coreauth.Auth{
		ID:       "auth-devin-test-swe16slow",
		Provider: "devin",
		Status:   coreauth.StatusActive,
		Attributes: map[string]string{
			"auth_kind": "oauth",
		},
	}

	registry := GlobalModelRegistry()
	registry.UnregisterClient(auth.ID)
	t.Cleanup(func() {
		registry.UnregisterClient(auth.ID)
	})

	service.registerModelsForAuth(context.Background(), auth)

	models := registry.GetModelsForClient(auth.ID)
	var foundSlow *internalregistry.ModelInfo
	for _, m := range models {
		if m != nil && m.ID == "devin/swe-1-6-slow" {
			foundSlow = m
			break
		}
	}
	if foundSlow == nil {
		t.Fatal("expected devin/swe-1-6-slow to be registered for devin auth")
	}
	if foundSlow.DisplayName != "SWE-1.6 Slow" {
		t.Errorf("DisplayName = %q, want 'SWE-1.6 Slow'", foundSlow.DisplayName)
	}
}

func TestXAIModelsForAuthMatchesUpstreamPath(t *testing.T) {
	models := internalregistry.GetXAIModels()
	ids := func(auth *coreauth.Auth) map[string]bool {
		out := make(map[string]bool)
		for _, model := range xAIModelsForAuth(auth, models) {
			out[model.ID] = true
		}
		return out
	}

	cli := ids(&coreauth.Auth{Attributes: map[string]string{"auth_kind": "oauth"}})
	for _, id := range []string{"grok-4.7", "grok-4.7-build-fast", "grok-4.6", "grok-4.5"} {
		if !cli[id] {
			t.Errorf("CLI-path xAI models missing %s", id)
		}
	}
	for _, id := range []string{"grok-composer-2.5-fast", "grok-3-mini", "grok-4.3"} {
		if cli[id] {
			t.Errorf("CLI-path xAI models unexpectedly include %s", id)
		}
	}

	api := ids(&coreauth.Auth{Metadata: map[string]any{"using_api": true}})
	for _, id := range []string{"grok-4.7", "grok-4.6", "grok-4.5", "grok-4.3", "grok-4.20-0309-reasoning"} {
		if !api[id] {
			t.Errorf("API-path xAI models missing %s", id)
		}
	}
	if api["grok-4.7-build-fast"] || api["grok-composer-2.5-fast"] {
		t.Error("API-path xAI models include a CLI-only or unverified model")
	}
}
