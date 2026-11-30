package executor

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	coreexecutor "github.com/udit19199/relay/internal/service/executor"
	translatorreg "github.com/udit19199/relay/internal/translator/registry"
)

func responsesMidSessionPayload(model string) []byte {
	return []byte(`{"model":"` + model + `","instructions":"Top rule","input":[` +
		`{"role":"user","content":[{"type":"input_text","text":"hi"}]},` +
		`{"role":"assistant","content":[{"type":"output_text","text":"ok"}]},` +
		`{"role":"developer","content":[{"type":"input_text","text":"Mid rule"}]},` +
		`{"role":"user","content":[{"type":"input_text","text":"go"}]}]}`)
}

func responsesPlacementAuth(attributes map[string]string) *coreauth.Auth {
	auth := midSystemAuth()
	for key, value := range attributes {
		auth.Attributes[key] = value
	}
	return auth
}

type responsesPlacementCall func(t *testing.T, ex *ClaudeExecutor, ctx context.Context, auth *coreauth.Auth, model string, payload []byte) error

var responsesPlacementCalls = map[string]responsesPlacementCall{
	"execute": func(t *testing.T, ex *ClaudeExecutor, ctx context.Context, auth *coreauth.Auth, model string, payload []byte) error {
		t.Helper()
		_, err := ex.Execute(ctx, auth, coreexecutor.Request{Model: model, Payload: payload},
			coreexecutor.Options{SourceFormat: translatorreg.FormatOpenAIResponse})
		return err
	},
	"stream": func(t *testing.T, ex *ClaudeExecutor, ctx context.Context, auth *coreauth.Auth, model string, payload []byte) error {
		t.Helper()
		result, err := ex.ExecuteStream(ctx, auth, coreexecutor.Request{Model: model, Payload: payload},
			coreexecutor.Options{SourceFormat: translatorreg.FormatOpenAIResponse})
		if err != nil {
			return err
		}
		for chunk := range result.Chunks {
			if chunk.Err != nil {
				return chunk.Err
			}
		}
		return nil
	},
	"count_tokens": func(t *testing.T, ex *ClaudeExecutor, ctx context.Context, auth *coreauth.Auth, model string, payload []byte) error {
		t.Helper()
		_, err := ex.CountTokens(ctx, auth, coreexecutor.Request{Model: model, Payload: payload},
			coreexecutor.Options{SourceFormat: translatorreg.FormatOpenAIResponse})
		return err
	},
}

func claudeSystemTurnTexts(body []byte) []string {
	var texts []string
	ojson.GetBytes(body, "messages").ForEach(func(_, message ojson.Result) bool {
		if message.Get("role").String() == "system" {
			texts = append(texts, claudeMessageContentText(message.Get("content")))
		}
		return true
	})
	return texts
}

func TestResponsesMidSessionSystemItemStaysInPlace(t *testing.T) {
	const model = "claude-sonnet-5"
	for name, call := range responsesPlacementCalls {
		t.Run(name, func(t *testing.T) {
			upstream := &midSystemUpstream{}
			ex := NewClaudeExecutor(midSystemConfig())
			if err := call(t, ex, upstream.context(t, nil), midSystemAuth(), model, responsesMidSessionPayload(model)); err != nil {
				t.Fatalf("call error = %v", err)
			}
			if !upstream.called {
				t.Fatal("expected the request to reach the upstream")
			}
			messages := ojson.GetBytes(upstream.body, "messages").Array()
			last := len(messages) - 1
			if last < 1 || messages[last].Get("role").String() != "system" || messages[last-1].Get("role").String() != "user" {
				t.Fatalf("want the developer turn right after the last user message; body=%s", upstream.body)
			}
			if got := claudeMessageContentText(messages[last].Get("content")); got != "Mid rule" {
				t.Fatalf("in-place system turn = %q, want %q; body=%s", got, "Mid rule", upstream.body)
			}
		})
	}
}

func TestResponsesMidSessionSystemItemKeepsTopLevelPathForLegacyModel(t *testing.T) {
	const model = "claude-sonnet-4-5"
	upstream := &midSystemUpstream{}
	ex := NewClaudeExecutor(midSystemConfig())
	if err := responsesPlacementCalls["execute"](t, ex, upstream.context(t, nil), midSystemAuth(), model, responsesMidSessionPayload(model)); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if texts := claudeSystemTurnTexts(upstream.body); len(texts) != 0 {
		t.Fatalf("legacy body carries system turns %q; body=%s", texts, upstream.body)
	}
	body := string(upstream.body)
	top, mid := strings.Index(body, "Top rule"), strings.Index(body, "Mid rule")
	if top < 0 || mid < 0 || mid < top {
		t.Fatalf("want both instructions in source order; body=%s", upstream.body)
	}
}

func TestResponsesMidSessionSystemItemUncloakedStaysTopLevel(t *testing.T) {
	const model = "claude-sonnet-5"
	upstream := &midSystemUpstream{}
	ex := NewClaudeExecutor(midSystemConfig())
	auth := responsesPlacementAuth(map[string]string{"cloak_mode": "never"})
	if err := responsesPlacementCalls["execute"](t, ex, upstream.context(t, nil), auth, model, responsesMidSessionPayload(model)); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if texts := claudeSystemTurnTexts(upstream.body); len(texts) != 0 {
		t.Fatalf("uncloaked body carries system turns %q; body=%s", texts, upstream.body)
	}
	system := ojson.GetBytes(upstream.body, "system.#.text").Raw
	if system != `["Top rule","Mid rule"]` {
		t.Fatalf("system = %s, want both instructions in source order; body=%s", system, upstream.body)
	}
}

func TestResponsesUnsupportedSystemPartStillRejected(t *testing.T) {
	for _, test := range []struct {
		name       string
		model      string
		attributes map[string]string
	}{
		{name: "legacy model", model: "claude-sonnet-4-5"},
		{name: "supported model", model: "claude-sonnet-5"},
		{name: "rebuild opt-in", model: "claude-sonnet-5", attributes: map[string]string{"rebuild_mid_system_message": "true"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := test.model
			upstream := &midSystemUpstream{}
			ex := NewClaudeExecutor(midSystemConfig())
			payload := []byte(`{"model":"` + model + `","input":[` +
				`{"role":"user","content":[{"type":"input_text","text":"hi"}]},` +
				`{"role":"developer","content":[{"type":"input_image","image_url":"https://example.com/a.png"}]},` +
				`{"role":"developer","content":[{"type":"input_text","text":"Mid rule"}]},` +
				`{"role":"user","content":[{"type":"input_text","text":"go"}]}]}`)
			err := responsesPlacementCalls["execute"](t, ex, upstream.context(t, nil), responsesPlacementAuth(test.attributes), model, payload)
			if err == nil {
				t.Fatalf("Execute() error = nil, want the unsupported part rejected; body=%s", upstream.body)
			}
			if upstream.called {
				t.Fatalf("upstream must not be called; body=%s", upstream.body)
			}
			var blockErr claudeCallerSystemBlockError
			if !errors.As(err, &blockErr) || blockErr.StatusCode() != http.StatusBadRequest {
				t.Fatalf("error = %v, want the unsupported system block rejected with a 400", err)
			}
		})
	}
}

func TestResponsesMidSessionSystemItemLocalCountTokensKeepsTopLevel(t *testing.T) {
	const model = "claude-sonnet-5"
	for _, attributes := range []map[string]string{
		{"base_url": "https://example.invalid"},
	} {
		upstream := &midSystemUpstream{}
		ex := NewClaudeExecutor(midSystemConfig())
		auth := responsesPlacementAuth(attributes)
		resp, err := ex.CountTokens(upstream.context(t, nil), auth, coreexecutor.Request{Model: model, Payload: responsesMidSessionPayload(model)},
			coreexecutor.Options{SourceFormat: translatorreg.FormatOpenAIResponse})
		if err != nil {
			t.Fatalf("CountTokens(%v) error = %v, want a local estimate", attributes, err)
		}
		if upstream.called {
			t.Fatalf("CountTokens(%v) must estimate locally for a custom base URL", attributes)
		}
		if len(resp.Payload) == 0 {
			t.Fatalf("CountTokens(%v) returned an empty payload", attributes)
		}
	}
}

func TestResponsesMidSessionSystemItemLateLegacyOverrideRejected(t *testing.T) {
	upstream := &midSystemUpstream{}
	cfg := midSystemConfig()
	cfg.Payload.Override = []config.PayloadRule{{
		Models: []config.PayloadModelRule{{Name: "*"}},
		Params: map[string]any{"model": "claude-haiku-4-5-20251001"},
	}}
	ex := NewClaudeExecutor(cfg)
	err := responsesPlacementCalls["execute"](t, ex, upstream.context(t, nil), midSystemAuth(), "claude-sonnet-5", responsesMidSessionPayload("claude-sonnet-5"))
	assertMidSystemRejected(t, err, upstream)
}
