package helps

import (
	"context"
	"net/http"

	"github.com/MoeForge/moego/ojson"
	multiagentv2 "github.com/udit19199/relay/internal/client/codex/optimize-multi-agent-v2"
	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	"github.com/udit19199/relay/internal/thinking"
	openaichatclaude "github.com/udit19199/relay/internal/translator/claude/openai/chat-completions"
	responsesclaude "github.com/udit19199/relay/internal/translator/claude/openai/responses"
	codexclaude "github.com/udit19199/relay/internal/translator/codex/claude"
	interactionsclaude "github.com/udit19199/relay/internal/translator/interactions/claude"
	openaiclaude "github.com/udit19199/relay/internal/translator/openai/claude"
	translatorreg "github.com/udit19199/relay/internal/translator/registry"
)

func RewriteCodexMultiAgentV2InputDoc(doc *ojson.Doc, ctx context.Context, headers http.Header, cfg *config.Config) bool {
	return multiagentv2.RewriteCodexMultiAgentV2InputDoc(doc, ctx, headers, cfg)
}

func RewriteCodexOrphanDelegationInputDoc(doc *ojson.Doc, ctx context.Context, headers http.Header, cfg *config.Config) bool {
	return multiagentv2.RewriteCodexOrphanDelegationInputForConfigDoc(doc, ctx, headers, cfg)
}

func TranslateRequestWithCodexMultiAgentV2(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, payload []byte, stream bool) []byte {
	if IsCodexUserAgent(headers) {
		payload = NormalizeCodexToolIntegerTypes(payload, headers)
	}
	return multiagentv2.TranslateRequestWithCodexMultiAgentV2(ctx, headers, cfg, from, to, model, payload, stream)
}

func TranslateRequestEnvelopeWithCodexMultiAgentV2(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, req translatorreg.RequestEnvelope) translatorreg.RequestEnvelope {
	return multiagentv2.TranslateRequestEnvelopeWithCodexMultiAgentV2(ctx, headers, cfg, from, to, req)
}

func TranslateRequestPairWithCodexMultiAgentV2(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, originalPayload, requestPayload []byte, stream bool) (original, working []byte) {
	req := translatorreg.RequestEnvelope{Format: from, Model: model, Stream: stream}
	original, working, _ = TranslateRequestEnvelopePairWithCodexMultiAgentV2(ctx, headers, cfg, from, to, req, originalPayload, requestPayload)
	return original, working
}

func TranslateRequestEnvelopePairWithCodexMultiAgentV2(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, req translatorreg.RequestEnvelope, originalPayload, requestPayload []byte) (original, working []byte, err error) {
	originalReq := req
	originalReq.Body = originalPayload
	originalTranslated := TranslateRequestEnvelopeWithCodexMultiAgentV2(ctx, headers, cfg, from, to, originalReq)
	original = originalTranslated.Body
	if sameByteSlice(originalPayload, requestPayload) {
		return original, append([]byte(nil), original...), originalTranslated.Err
	}
	workingReq := req
	workingReq.Body = requestPayload
	workingTranslated := TranslateRequestEnvelopeWithCodexMultiAgentV2(ctx, headers, cfg, from, to, workingReq)
	return original, workingTranslated.Body, workingTranslated.Err
}

func sameByteSlice(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return &a[0] == &b[0]
}

func TranslateRequestPairWithAPIKeyModelCompatibility(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, originalPayload, requestPayload []byte, stream, isCompat bool) (original, working []byte) {
	original, working, _ = translateRequestPairWithAPIKeyModelCompatibility(ctx, headers, cfg, from, to, model, originalPayload, requestPayload, stream, isCompat)
	return original, working
}

func TranslateRequestPairReturningError(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, originalPayload, requestPayload []byte, stream, isCompat bool) ([]byte, []byte, error) {
	return translateRequestPairWithAPIKeyModelCompatibility(ctx, headers, cfg, from, to, model, originalPayload, requestPayload, stream, isCompat)
}

func translateRequestPairWithAPIKeyModelCompatibility(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, originalPayload, requestPayload []byte, stream, isCompat bool) (original, working []byte, err error) {
	original, err = translateRequestWithAPIKeyModelCompatibilityForExecutor(ctx, headers, cfg, "", from, to, model, originalPayload, stream, isCompat)
	if sameByteSlice(originalPayload, requestPayload) {
		return original, append([]byte(nil), original...), err
	}
	working, err = translateRequestWithAPIKeyModelCompatibilityForExecutor(ctx, headers, cfg, "", from, to, model, requestPayload, stream, isCompat)
	return original, working, err
}

func TranslateRequestWithAPIKeyModelCompatibility(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, payload []byte, stream, isCompat bool) []byte {
	return TranslateRequestWithAPIKeyModelCompatibilityForExecutor(ctx, headers, cfg, "", from, to, model, payload, stream, isCompat)
}

func TranslateRequestWithAPIKeyModelCompatibilityForExecutor(ctx context.Context, headers http.Header, cfg *config.Config, targetExecutor string, from, to translatorreg.Format, model string, payload []byte, stream, isCompat bool) []byte {
	body, _ := translateRequestWithAPIKeyModelCompatibilityForExecutor(ctx, headers, cfg, targetExecutor, from, to, model, payload, stream, isCompat)
	return body
}

func TranslateRequestReturningError(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, payload []byte, stream, isCompat bool) ([]byte, error) {
	return TranslateRequestReturningErrorForExecutor(ctx, headers, cfg, "", from, to, model, payload, stream, isCompat)
}

func TranslateRequestReturningErrorForExecutor(ctx context.Context, headers http.Header, cfg *config.Config, targetExecutor string, from, to translatorreg.Format, model string, payload []byte, stream, isCompat bool) ([]byte, error) {
	return translateRequestWithAPIKeyModelCompatibilityForExecutor(ctx, headers, cfg, targetExecutor, from, to, model, payload, stream, isCompat)
}

func translateRequestWithAPIKeyModelCompatibilityForExecutor(ctx context.Context, headers http.Header, cfg *config.Config, targetExecutor string, from, to translatorreg.Format, model string, payload []byte, stream, isCompat bool) ([]byte, error) {
	needsIntNorm := IsCodexUserAgent(headers) && !isCodexTargetExecutor(targetExecutor)
	if !isCompat {
		if needsIntNorm {
			payload = NormalizeCodexToolIntegerTypes(payload, headers)
		}
		return translateRequestWithCodexMultiAgentV2Checked(ctx, headers, cfg, from, to, model, payload, stream)
	}
	if from == translatorreg.FormatOpenAIResponse {
		if len(payload) > 0 {
			doc := ojson.NewDoc(payload)
			changed := false
			if needsIntNorm && NormalizeCodexToolIntegerTypesDoc(doc, headers) {
				changed = true
			}
			if RewriteCodexOrphanDelegationInputDoc(doc, ctx, headers, cfg) {
				changed = true
			}
			if to != translatorreg.FormatCodex && to != translatorreg.FormatOpenAIResponse {
				if multiagentv2.RewriteCodexMultiAgentV2InputDoc(doc, ctx, headers, cfg, isCompat) {
					changed = true
				}
			}
			if changed {
				payload = doc.Bytes()
			}
		}
	} else if needsIntNorm {
		payload = NormalizeCodexToolIntegerTypes(payload, headers)
	}

	var translated []byte
	var convertErr error
	switch {
	case from == translatorreg.FormatClaude && to == translatorreg.FormatCodex:
		translated, convertErr = codexclaude.ConvertClaudeRequestToCodexWithCompatContext(ctx, model, payload, stream)
	case from == translatorreg.FormatClaude && to == translatorreg.FormatInteractions:
		translated, convertErr = interactionsclaude.ConvertClaudeRequestToInteractionsWithCompat(model, payload, stream)
	case from == translatorreg.FormatClaude && to == translatorreg.FormatOpenAI:
		translated, convertErr = openaiclaude.ConvertClaudeRequestToOpenAIWithCompat(model, payload, stream)
	case from == translatorreg.FormatOpenAI && to == translatorreg.FormatClaude:
		translated, convertErr = openaichatclaude.ConvertOpenAIRequestToClaudeWithCompat(model, payload, stream)
	case from == translatorreg.FormatOpenAIResponse && to == translatorreg.FormatClaude:
		translated, convertErr = responsesclaude.ConvertOpenAIResponsesRequestToClaudeWithCompatContext(ctx, model, payload, stream)
	default:
		return translateRequestWithCodexMultiAgentV2Checked(ctx, headers, cfg, from, to, model, payload, stream)
	}

	summaryConfig := thinking.ExtractTranslatedSummaryConfig(payload, from.String(), to.String())
	translated = thinking.ApplySummaryConfigForModel(translated, to.String(), model, summaryConfig)
	return translated, convertErr
}

func HasCodexMultiAgentV2NamespaceConflictDoc(doc *ojson.Doc) bool {
	return multiagentv2.HasCodexMultiAgentV2NamespaceConflictDoc(doc)
}

func OptimizeCodexMultiAgentV2RequestForAuthDoc(doc *ojson.Doc, ctx context.Context, headers http.Header, cfg *config.Config, auth *coreauth.Auth, isCompat bool) bool {
	if doc == nil || doc.Len() == 0 {
		return false
	}
	if auth != nil && auth.AuthKind() == coreauth.AuthKindAPIKey {
		cfg = cfg.ForAPIKey()
	}
	multiagentv2.RewriteCodexOrphanDelegationInputForConfigDoc(doc, ctx, headers, cfg)
	optimized := multiagentv2.OptimizeCodexMultiAgentV2RequestDoc(doc, ctx, headers, cfg)
	if isCompat {
		multiagentv2.RewriteCodexMultiAgentV2InputDoc(doc, ctx, headers, cfg, true)
	}
	return optimized
}

func RestoreCodexMultiAgentV2Response(payload []byte, optimized bool) []byte {
	return multiagentv2.RestoreCodexMultiAgentV2Response(payload, optimized)
}

func translateRequestWithCodexMultiAgentV2Checked(ctx context.Context, headers http.Header, cfg *config.Config, from, to translatorreg.Format, model string, payload []byte, stream bool) ([]byte, error) {
	translated := multiagentv2.TranslateRequestEnvelopeWithCodexMultiAgentV2(ctx, headers, cfg, from, to, translatorreg.RequestEnvelope{Format: from, Model: model, Stream: stream, Body: payload})
	return translated.Body, translated.Err
}
