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
