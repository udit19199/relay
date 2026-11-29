package executor

import (
	"context"
	"net/http"
	"testing"

	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func boolPtr(b bool) *bool {
	return &b
}

func TestCodexPerCredentialDisableCloaking_HTTP_ExplicitTrue(t *testing.T) {
	cfg := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: false,
		},
	}

	auth := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"api_key":                "custom-key",
			"base_url":               "https://example.com/v1",
			"header:User-Agent":      "CustomAgent/1.0",
			"header:Originator":      "CustomOriginator",
			"codex_disable_cloaking": "true",
		},
	}

	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}

	applyCodexHeadersFromSources(req, auth, "test-token", false, cfg, nil)

	if got := req.Header.Get("User-Agent"); got != "CustomAgent/1.0" {
		t.Errorf("User-Agent = %q, want %q", got, "CustomAgent/1.0")
	}
	if got := req.Header.Get("Originator"); got != "CustomOriginator" {
		t.Errorf("Originator = %q, want %q", got, "CustomOriginator")
	}
}

func TestCodexPerCredentialDisableCloaking_HTTP_ExplicitFalseOverridesGlobalTrue(t *testing.T) {
	cfg := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: true,
		},
	}

	auth := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"api_key":                "cloaked-key",
			"base_url":               "https://example.com/v1",
			"header:User-Agent":      "CustomAgent/1.0",
			"header:Originator":      "CustomOriginator",
			"codex_disable_cloaking": "false",
		},
	}

	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}

	applyCodexHeadersFromSources(req, auth, "test-token", false, cfg, nil)

	// Since disable-codex-cloaking is explicitly false on the credential, cloaking should be enforced.
	if got := req.Header.Get("User-Agent"); got != codexUserAgent {
		t.Errorf("User-Agent = %q, want %q", got, codexUserAgent)
	}
	if got := req.Header.Get("Originator"); got != codexOriginator {
		t.Errorf("Originator = %q, want %q", got, codexOriginator)
	}
}

func TestCodexPerCredentialDisableCloaking_HTTP_FallbackToGlobal(t *testing.T) {
	// 1. Global true, credential nil -> cloaking disabled
	cfgGlobalTrue := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: true,
		},
	}

	authNil := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"api_key":           "key-nil",
			"base_url":          "https://example.com/v1",
			"header:User-Agent": "CustomAgent/1.0",
			"header:Originator": "CustomOriginator",
		},
	}

	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}
	applyCodexHeadersFromSources(req, authNil, "test-token", false, cfgGlobalTrue, nil)
	if got := req.Header.Get("User-Agent"); got != "CustomAgent/1.0" {
		t.Errorf("Global true fallback User-Agent = %q, want %q", got, "CustomAgent/1.0")
	}

	// 2. Global false, credential nil -> cloaking enabled
	cfgGlobalFalse := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: false,
		},
	}

	req2, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}
	applyCodexHeadersFromSources(req2, authNil, "test-token", false, cfgGlobalFalse, nil)
	if got := req2.Header.Get("User-Agent"); got != codexUserAgent {
		t.Errorf("Global false fallback User-Agent = %q, want %q", got, codexUserAgent)
	}
}

func TestCodexPerCredentialDisableCloaking_WebSocket_ExplicitTrue(t *testing.T) {
	cfg := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: false,
		},
	}

	auth := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"api_key":                "custom-key",
			"base_url":               "https://example.com/v1",
			"header:User-Agent":      "CustomWSAgent/1.0",
			"header:Originator":      "CustomWSOriginator",
			"codex_disable_cloaking": "true",
		},
	}

	headers := applyCodexWebsocketHeaders(context.Background(), nil, auth, "test-token", cfg, true)

	if got := headers.Get("User-Agent"); got != "CustomWSAgent/1.0" {
		t.Errorf("WebSocket User-Agent = %q, want %q", got, "CustomWSAgent/1.0")
	}
	if got := headers.Get("Originator"); got != "CustomWSOriginator" {
		t.Errorf("WebSocket Originator = %q, want %q", got, "CustomWSOriginator")
	}
}

func TestCodexPerCredentialDisableCloaking_WebSocket_ExplicitFalseOverridesGlobalTrue(t *testing.T) {
	cfg := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: true,
		},
	}

	auth := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"api_key":                "custom-key",
			"base_url":               "https://example.com/v1",
			"header:User-Agent":      "CustomWSAgent/1.0",
			"header:Originator":      "CustomWSOriginator",
			"codex_disable_cloaking": "false",
		},
	}

	headers := applyCodexWebsocketHeaders(context.Background(), nil, auth, "test-token", cfg, true)

	if got := headers.Get("User-Agent"); got != codexUserAgent {
		t.Errorf("WebSocket User-Agent = %q, want %q", got, codexUserAgent)
	}
	if got := headers.Get("Originator"); got != codexOriginator {
		t.Errorf("WebSocket Originator = %q, want %q", got, codexOriginator)
	}
}

func TestCodexPerCredentialDisableCloaking_OAuthUnaffectedByAPIKeyOverride(t *testing.T) {
	cfg := &config.Config{
		Codex: config.CodexConfig{
			DisableCodexCloaking: false,
		},
	}

	// OAuth credential (does not match codex-api-key)
	oauthAuth := &coreauth.Auth{
		Provider: "codex",
		Attributes: map[string]string{
			"auth_kind": "oauth",
		},
		Metadata: map[string]any{
			"account_id": "acc-123",
		},
	}

	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	if err != nil {
		t.Fatalf("http.NewRequest failed: %v", err)
	}

	applyCodexHeadersFromSources(req, oauthAuth, "oauth-token", false, cfg, nil)

	// OAuth credential must remain cloaked with official Codex identity
	if got := req.Header.Get("User-Agent"); got != codexUserAgent {
		t.Errorf("OAuth User-Agent = %q, want %q", got, codexUserAgent)
	}
	if got := req.Header.Get("Originator"); got != codexOriginator {
		t.Errorf("OAuth Originator = %q, want %q", got, codexOriginator)
	}
}
