package helps_test

import (
	"context"
	"net/http"

	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/udit19199/relay/internal/registry"
	helps "github.com/udit19199/relay/internal/runtime/executor/helps"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	coreexecutor "github.com/udit19199/relay/internal/service/executor"
	_ "github.com/udit19199/relay/internal/thinking/provider/claude"
	_ "github.com/udit19199/relay/internal/thinking/provider/codex"
	_ "github.com/udit19199/relay/internal/thinking/provider/openai"
	_ "github.com/udit19199/relay/internal/translator"
	translatorreg "github.com/udit19199/relay/internal/translator/registry"
)

type configuredThinkingExecutor struct {
	seenModel        string
	resolved         bool
	selectedInfo     *registry.ModelInfo
	provider         string
	targetFormat     string
	body             []byte
	translateRequest bool
	translatedBody   []byte
}

func (e *configuredThinkingExecutor) Identifier() string {
	if e.provider != "" {
		return e.provider
	}
	return "claude"
}

func (e *configuredThinkingExecutor) Execute(_ context.Context, _ *coreauth.Auth, req coreexecutor.Request, opts coreexecutor.Options) (coreexecutor.Response, error) {
	e.seenModel = req.Model
	modelInfo, resolved := coreauth.ResolvedAPIKeyModelInfo(req)
	e.resolved = resolved && modelInfo != nil
	e.selectedInfo, _ = coreauth.ResolvedModelInfo(req)
	body := []byte(`{"thinking":{"type":"adaptive"},"output_config":{"effort":"low"}}`)
	if e.body != nil {
		body = e.body
	}
	if e.translateRequest {
		body = translatorreg.TranslateRequest(opts.SourceFormat, translatorreg.FormatClaude, req.Model, req.Payload, opts.Stream)
		e.translatedBody = append(e.translatedBody[:0], body...)
	}
	toFormat := e.targetFormat
	if toFormat == "" {
		toFormat = "claude"
	}
	out, err := helps.ApplyRequestThinking(body, req, opts, opts.SourceFormat.String(), toFormat, e.Identifier())
	return coreexecutor.Response{Payload: out}, err
}

func (e *configuredThinkingExecutor) ExecuteStream(ctx context.Context, auth *coreauth.Auth, req coreexecutor.Request, opts coreexecutor.Options) (*coreexecutor.StreamResult, error) {
	response, err := e.Execute(ctx, auth, req, opts)
	if err != nil {
		return nil, err
	}
	chunks := make(chan coreexecutor.StreamChunk, 1)
	chunks <- coreexecutor.StreamChunk{Payload: response.Payload}
	close(chunks)
	return &coreexecutor.StreamResult{Chunks: chunks}, nil
}

func (*configuredThinkingExecutor) Refresh(_ context.Context, auth *coreauth.Auth) (*coreauth.Auth, error) {
	return auth, nil
}

func (e *configuredThinkingExecutor) CountTokens(ctx context.Context, auth *coreauth.Auth, req coreexecutor.Request, opts coreexecutor.Options) (coreexecutor.Response, error) {
	return e.Execute(ctx, auth, req, opts)
}

func (*configuredThinkingExecutor) HttpRequest(context.Context, *coreauth.Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}

func TestApplyRequestThinkingConfigurationUpdateCrossProtocol(t *testing.T) {
	const current = `{"reasoning":{"effort":"xhigh"},"input":[{"type":"configuration_update","reasoning":{"effort":"low"}},{"type":"configuration_update","reasoning":{"effort":"high"}}]}`
	const original = `{"reasoning":{"effort":"xhigh"},"input":[{"type":"configuration_update","reasoning":{"effort":"low"}}]}`
	for _, tc := range []struct {
		name     string
		format   string
		body     string
		path     string
		want     string
		noSource bool
	}{
		{name: "Codex uses current update without bound model", format: "codex", body: `{"reasoning":{"effort":"xhigh"},"input":[{"role":"user","content":"ok"}]}`, path: "reasoning.effort", want: "high"},
		{name: "OpenAI Chat uses current update", format: "openai", body: `{"reasoning_effort":"medium","messages":[]}`, path: "reasoning_effort", want: "high"},
		{name: "Claude uses current update", format: "claude", body: `{"thinking":{"type":"adaptive"},"output_config":{"effort":"medium"},"max_tokens":4096}`, path: "output_config.effort", want: "high"},
		{name: "empty current payload falls back to original", format: "openai", body: `{"reasoning_effort":"medium","messages":[]}`, path: "reasoning_effort", want: "low", noSource: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := coreexecutor.Request{Model: "task5-unknown-route", Payload: []byte(current)}
			if tc.noSource {
				req.Payload = nil
			}
			out, err := helps.ApplyRequestThinking([]byte(tc.body), req, coreexecutor.Options{OriginalRequest: []byte(original)}, "openai-response", tc.format, tc.format)
			if err != nil {
				t.Fatalf("ApplyRequestThinking() error = %v", err)
			}
			if got := ojson.GetBytes(out, tc.path).String(); got != tc.want {
				t.Fatalf("%s = %q, want %q; body=%s", tc.path, got, tc.want, out)
			}
		})
	}
}
