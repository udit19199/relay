package auth

import (
	"maps"
	"strings"

	"github.com/udit19199/relay/internal/registry"
	coreexecutor "github.com/udit19199/relay/internal/service/executor"
	"github.com/udit19199/relay/internal/thinking"
)

const (
	resolvedAPIKeyModelInfoMetadataKey     = "cliproxy.resolved_api_key_model_info"
	resolvedCodexOAuthModelInfoMetadataKey = "cliproxy.resolved_codex_oauth_model_info"
)

type apiKeyModelCapabilityRoute struct {
	upstreamModel string
	modelInfo     *registry.ModelInfo
}

type apiKeyModelCapabilityTable map[string]map[string][]apiKeyModelCapabilityRoute

type apiKeyModelRoutingSnapshot struct{}

func isConfiguredModelRoutingAuth(auth *Auth) bool {
	if auth != nil && auth.AuthKind() == AuthKindAPIKey {
		return true
	}
	if auth == nil || auth.AuthSourceKind() != AuthSourceConfig || auth.Attributes == nil {
		return false
	}
	return strings.TrimSpace(auth.Attributes["compat_name"]) != ""
}

func (m *Manager) loadAPIKeyModelRouting() *apiKeyModelRoutingSnapshot {
	if m == nil {
		return &apiKeyModelRoutingSnapshot{}
	}
	snapshot, _ := m.apiKeyModelRouting.Load().(*apiKeyModelRoutingSnapshot)
	if snapshot == nil {
		return &apiKeyModelRoutingSnapshot{}
	}
	return snapshot
}

// ResolvedAPIKeyModelInfo returns the exact configured model definition bound to
// this API-key execution attempt.
func ResolvedAPIKeyModelInfo(req coreexecutor.Request) (*registry.ModelInfo, bool) {
	modelInfo, ok := req.Metadata[resolvedAPIKeyModelInfoMetadataKey].(*registry.ModelInfo)
	if !ok || modelInfo == nil {
		return nil, false
	}
	return modelInfo, true
}

// ResolvedModelInfo returns the authoritative model capabilities bound to this execution attempt.
func ResolvedModelInfo(req coreexecutor.Request) (*registry.ModelInfo, bool) {
	if modelInfo, ok := req.Metadata[resolvedCodexOAuthModelInfoMetadataKey].(*registry.ModelInfo); ok && modelInfo != nil {
		return modelInfo, true
	}
	return ResolvedAPIKeyModelInfo(req)
}

func (m *Manager) attachResolvedAPIKeyModelInfo(req coreexecutor.Request, auth *Auth, routeModel, upstreamModel string) coreexecutor.Request {
	return attachResolvedAPIKeyModelInfo(m.loadAPIKeyModelRouting(), req, auth, routeModel, upstreamModel)
}

func attachResolvedExecutionModelInfo(routing *apiKeyModelRoutingSnapshot, req coreexecutor.Request, auth *Auth, routeModel, upstreamModel string, restoreExecutionModel bool) coreexecutor.Request {
	if restoreExecutionModel {
		if !authProviderIs(auth, "codex") {
			return req
		}
		routeModel, upstreamModel = req.Model, req.Model
	}
	return attachResolvedAPIKeyModelInfo(routing, req, auth, routeModel, upstreamModel)
}

func attachResolvedAPIKeyModelInfo(routing *apiKeyModelRoutingSnapshot, req coreexecutor.Request, auth *Auth, routeModel, upstreamModel string) coreexecutor.Request {
	_ = routing
	_ = routeModel
	modelInfo, ok := lookupCodexOAuthModelCapability(auth, upstreamModel)
	metadataKey := resolvedCodexOAuthModelInfoMetadataKey
	if !ok {
		_, hadAPIKey := req.Metadata[resolvedAPIKeyModelInfoMetadataKey]
		_, hadOAuth := req.Metadata[resolvedCodexOAuthModelInfoMetadataKey]
		if !hadAPIKey && !hadOAuth {
			return req
		}
	}
	metadata := make(map[string]any, len(req.Metadata)+1)
	maps.Copy(metadata, req.Metadata)
	delete(metadata, resolvedAPIKeyModelInfoMetadataKey)
	delete(metadata, resolvedCodexOAuthModelInfoMetadataKey)
	if ok {
		metadata[metadataKey] = modelInfo
	}
	req.Metadata = metadata
	return req
}

func lookupCodexOAuthModelCapability(auth *Auth, upstreamModel string) (*registry.ModelInfo, bool) {
	if !authProviderIs(auth, "codex") || auth.AuthKind() != AuthKindOAuth {
		return nil, false
	}
	var models []*registry.ModelInfo
	switch strings.ToLower(strings.TrimSpace(auth.Attributes["plan_type"])) {
	case "plus":
		models = registry.GetCodexPlusModels()
	case "team", "business", "go":
		models = registry.GetCodexTeamModels()
	case "free":
		models = registry.GetCodexFreeModels()
	default:
		models = registry.GetCodexProModels()
	}
	selected := strings.TrimSpace(thinking.ParseSuffix(strings.TrimSpace(upstreamModel)).ModelName)
	for _, model := range models {
		if model != nil && strings.EqualFold(model.ID, selected) {
			return model, true
		}
	}
	return nil, false
}
