package service

import (
	"context"
	"fmt"
	"testing"

	internalregistry "github.com/udit19199/relay/internal/registry"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func TestRegisterModelsForAuthCodexConfigurationUpdate(t *testing.T) {
	capableID := ""
	for _, model := range internalregistry.GetCodexProModels() {
		if model.SupportConfigurationUpdate {
			capableID = model.ID
			break
		}
	}
	if capableID == "" {
		t.Fatal("expected an OAuth Codex model supporting configuration_update")
	}

	modelRegistry := internalregistry.GetGlobalRegistry()
	oauthID := "codex-config-update-oauth"
	apiKeyID := "codex-config-update-apikey"
	modelRegistry.UnregisterClient(oauthID)
	modelRegistry.UnregisterClient(apiKeyID)
	t.Cleanup(func() {
		modelRegistry.UnregisterClient(apiKeyID)
		modelRegistry.UnregisterClient(oauthID)
	})

	service := &Service{}
	service.registerModelsForAuth(context.Background(), &coreauth.Auth{
		ID: oauthID, Provider: "codex", Status: coreauth.StatusActive,
		Attributes: map[string]string{"plan_type": "pro"},
	})
	service.registerModelsForAuth(context.Background(), &coreauth.Auth{
		ID: apiKeyID, Provider: "codex", Status: coreauth.StatusActive,
		Attributes: map[string]string{
			coreauth.AttributeAuthKind: coreauth.AuthKindAPIKey,
			coreauth.AttributeAPIKey:   "config-update-key",
		},
	})

	foundOAuth := false
	for _, model := range modelRegistry.GetModelsForClient(oauthID) {
		if model.ID == capableID {
			foundOAuth = true
			if !model.SupportConfigurationUpdate {
				t.Fatalf("OAuth model %q lost configuration_update support", capableID)
			}
		}
	}
	if !foundOAuth {
		t.Fatalf("OAuth model %q not registered", capableID)
	}
	for _, model := range modelRegistry.GetModelsForClient(apiKeyID) {
		if model.SupportConfigurationUpdate {
			t.Errorf("API-key model %q unexpectedly supports configuration_update", model.ID)
		}
	}
	for _, model := range modelRegistry.GetAvailableModels("openai") {
		if _, exposed := model["support_configuration_update"]; exposed {
			t.Fatalf("public model list exposed configuration_update: %+v", model)
		}
	}
}

func TestRegisterModelsForAuthCodexAPIKeyModels(t *testing.T) {
	defaultModels := internalregistry.GetCodexProModels()
	if len(defaultModels) == 0 {
		t.Fatal("expected Codex Pro default models")
	}
	excludedModelID := defaultModels[0].ID

	tests := []struct {
		name       string
		attributes map[string]string
		wantIDs    map[string]struct{}
		wantAlias  string
	}{
		{
			name: "defaults without explicit aliases",
			attributes: map[string]string{
				coreauth.AttributeAPIKey: "default-key",
			},
			wantIDs: codexModelIDSet(defaultModels),
		},
		{
			name: "per-auth alias is published",
			attributes: map[string]string{
				coreauth.AttributeAPIKey: "configured-key",
				"model_aliases":          fmt.Sprintf(`[{"name":%q,"alias":"configured-codex","fork":true}]`, defaultModels[0].ID),
			},
			wantIDs:   codexModelIDSet(defaultModels),
			wantAlias: "configured-codex",
		},
		{
			name: "exclusions apply to defaults",
			attributes: map[string]string{
				coreauth.AttributeAPIKey: "excluded-key",
				"excluded_models":        excludedModelID,
			},
			wantIDs: codexModelIDSet(defaultModels[1:]),
		},
	}

	for index := range tests {
		testCase := tests[index]
		t.Run(testCase.name, func(t *testing.T) {
			authID := fmt.Sprintf("codex-api-key-models-%d", index)
			modelRegistry := internalregistry.GetGlobalRegistry()
			modelRegistry.UnregisterClient(authID)
			t.Cleanup(func() { modelRegistry.UnregisterClient(authID) })

			attributes := map[string]string{coreauth.AttributeAuthKind: coreauth.AuthKindAPIKey}
			for key, value := range testCase.attributes {
				attributes[key] = value
			}
			auth := &coreauth.Auth{
				ID:         authID,
				Provider:   "codex",
				Status:     coreauth.StatusActive,
				Attributes: attributes,
			}

			service := &Service{}
			service.registerModelsForAuth(context.Background(), auth)
			gotIDs := codexModelIDSet(modelRegistry.GetModelsForClient(authID))
			for modelID := range testCase.wantIDs {
				if _, ok := gotIDs[modelID]; !ok {
					t.Errorf("missing registered model %q", modelID)
				}
			}
			if testCase.wantAlias != "" {
				if _, ok := gotIDs[testCase.wantAlias]; !ok {
					t.Errorf("missing per-auth alias %q", testCase.wantAlias)
				}
			}
			if len(testCase.wantIDs) == len(gotIDs) && testCase.wantAlias == "" {
				return
			}
			if testCase.wantAlias == "" && len(gotIDs) != len(testCase.wantIDs) {
				t.Fatalf("registered model IDs = %#v, want %#v", gotIDs, testCase.wantIDs)
			}
		})
	}
}

func codexModelIDSet(models []*internalregistry.ModelInfo) map[string]struct{} {
	ids := make(map[string]struct{}, len(models))
	for _, model := range models {
		if model != nil && model.ID != "" {
			ids[model.ID] = struct{}{}
		}
	}
	return ids
}

func openAIModelIDSet(models []map[string]any) map[string]struct{} {
	ids := make(map[string]struct{}, len(models))
	for _, model := range models {
		if modelID, ok := model["id"].(string); ok && modelID != "" {
			ids[modelID] = struct{}{}
		}
	}
	return ids
}
