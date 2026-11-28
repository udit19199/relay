package management

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	"github.com/udit19199/relay/internal/watcher/synthesizer"
)

func TestConfigV8APIKeysExposeAuthIndex_Issue6287(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	rawYAML := `config-version: 8
port: 8317
api-keys:
  codex:
    - name: codex-group
      base-url: https://api.openai.invalid
      keys:
        - api-key: sk-codex-1
        - api-key: sk-codex-2
  claude:
    - name: claude-group
      base-url: https://api.anthropic.invalid
      keys:
        - api-key: sk-claude-1
`
	if err := os.WriteFile(path, []byte(rawYAML), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}

	synth := synthesizer.NewConfigSynthesizer()
	synthCtx := &synthesizer.SynthesisContext{
		Config:      cfg,
		Now:         time.Now(),
		IDGenerator: synthesizer.NewStableIDGenerator(),
	}
	auths, err := synth.Synthesize(synthCtx)
	if err != nil {
		t.Fatalf("synthesize auths: %v", err)
	}

	manager := coreauth.NewManager(nil, nil, nil)
	expectedIndexes := make(map[string]string)
	for _, a := range auths {
		if _, errReg := manager.Register(context.Background(), a); errReg != nil {
			t.Fatalf("register auth: %v", errReg)
		}
		apiKey := a.Attributes["api_key"]
		idx := a.EnsureIndex()
		if idx == "" {
			t.Fatalf("auth %s has empty EnsureIndex", a.ID)
		}
		name := a.Provider
		if apiKey != "" {
			expectedIndexes[name+":"+apiKey] = idx
		} else {
			expectedIndexes[name+":keyless"] = idx
		}
	}

	h := &Handler{cfg: cfg, configFilePath: path, authManager: manager}

	router := gin.New()
	router.GET("/v8/management/config", h.ConfigV8)
	router.GET("/v8/management/config.yaml", h.ConfigV8)
	router.GET("/v8/management/config/*path", h.ConfigV8)
	router.PUT("/v8/management/config/*path", h.ConfigV8)
	router.PATCH("/v8/management/config", h.ConfigV8)

	// 1. GET /v8/management/config/api-keys/codex
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys/codex", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config/api-keys/codex: status=%d body=%s", rec.Code, rec.Body.String())
	}

	var codexGroups []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &codexGroups); err != nil {
		t.Fatalf("decode codex groups: %v", err)
	}
	if len(codexGroups) != 1 {
		t.Fatalf("expected 1 codex group, got %d", len(codexGroups))
	}
	keys, ok := codexGroups[0]["keys"].([]any)
	if !ok || len(keys) != 2 {
		t.Fatalf("expected 2 keys in codex group, got %#v", codexGroups[0]["keys"])
	}
	for i, k := range keys {
		keyMap, ok := k.(map[string]any)
		if !ok {
			t.Fatalf("key %d is not map: %#v", i, k)
		}
		apiKey, _ := keyMap["api-key"].(string)
		authIndex, _ := keyMap["auth_index"].(string)
		wantIndex := expectedIndexes["codex:"+apiKey]
		if wantIndex == "" {
			t.Fatalf("missing expected index for codex key %s", apiKey)
		}
		if authIndex != wantIndex {
			t.Fatalf("codex key %s: auth_index = %q, want %q", apiKey, authIndex, wantIndex)
		}
	}

	// 2. GET /v8/management/config/api-keys
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config/api-keys: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var allAPIKeys map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &allAPIKeys); err != nil {
		t.Fatalf("decode all api-keys: %v", err)
	}
	claudeVal, ok := allAPIKeys["claude"].([]any)
	if !ok || len(claudeVal) != 1 {
		t.Fatalf("expected claude in api-keys, got %#v", allAPIKeys["claude"])
	}
	claudeGroup := claudeVal[0].(map[string]any)
	claudeKeys := claudeGroup["keys"].([]any)
	claudeKeyMap := claudeKeys[0].(map[string]any)
	if got := claudeKeyMap["auth_index"]; got != expectedIndexes["claude:sk-claude-1"] {
		t.Fatalf("claude key auth_index = %q, want %q", got, expectedIndexes["claude:sk-claude-1"])
	}

	// 3. GET /v8/management/config (root)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fullConfig map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fullConfig); err != nil {
		t.Fatalf("decode full config: %v", err)
	}
	configAPIKeys, ok := fullConfig["api-keys"].(map[string]any)
	if !ok {
		t.Fatalf("full config missing api-keys object: %#v", fullConfig["api-keys"])
	}
	codexFromRoot := configAPIKeys["codex"].([]any)[0].(map[string]any)["keys"].([]any)[0].(map[string]any)
	if got := codexFromRoot["auth_index"]; got != expectedIndexes["codex:sk-codex-1"] {
		t.Fatalf("root config codex auth_index = %q, want %q", got, expectedIndexes["codex:sk-codex-1"])
	}

	// 4. GET /v8/management/config.yaml should not contain auth_index
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config.yaml", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config.yaml: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "auth_index") {
		t.Fatal("config.yaml output must not contain auth_index")
	}

	// 5. PUT round-trip with payload containing auth_index
	codexJSON, _ := json.Marshal(codexGroups)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/v8/management/config/api-keys/codex", strings.NewReader(string(codexJSON)))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /v8/management/config/api-keys/codex with auth_index: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Verify disk config does not have auth_index
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "auth_index") {
		t.Fatal("saved config.yaml must not contain auth_index")
	}

	// 6. PATCH on root containing auth_index in api-keys
	patchBody := `{"api-keys":{"claude":[{"name":"claude-group","base-url":"https://api.anthropic.invalid","keys":[{"api-key":"sk-claude-1","auth_index":"arbitrary-ignore"}]}]}}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/v8/management/config", strings.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /v8/management/config with auth_index: status=%d body=%s", rec.Code, rec.Body.String())
	}

	saved, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "auth_index") {
		t.Fatal("saved config.yaml after PATCH must not contain auth_index")
	}

	// 7. Fallback when authManager is nil
	hNoManager := &Handler{cfg: cfg, configFilePath: path, authManager: nil}
	routerNoManager := gin.New()
	routerNoManager.GET("/v8/management/config/*path", hNoManager.ConfigV8)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys/codex", nil)
	routerNoManager.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET with nil authManager: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var noManagerGroups []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &noManagerGroups); err != nil {
		t.Fatalf("decode codex groups: %v", err)
	}
	key0 := noManagerGroups[0]["keys"].([]any)[0].(map[string]any)
	if got := key0["auth_index"]; got != expectedIndexes["codex:sk-codex-1"] {
		t.Fatalf("fallback auth_index = %q, want %q", got, expectedIndexes["codex:sk-codex-1"])
	}

	// 8. Meta provider with omitted base-url defaults to https://api.meta.ai/v1 matching runtime
	// 9. Explicit empty proxy-url on key overrides group proxy-url
	proxyYAML := `config-version: 8
port: 8317
api-keys:
  codex:
    - name: codex-proxy-group
      base-url: https://api.openai.invalid
      proxy-url: http://proxy.group.invalid:8080
      keys:
        - api-key: sk-codex-proxy-inherited
        - api-key: sk-codex-proxy-explicit-empty
          proxy-url: ""
`
	proxyPath := filepath.Join(dir, "proxy-config.yaml")
	if errWrite := os.WriteFile(proxyPath, []byte(proxyYAML), 0600); errWrite != nil {
		t.Fatal(errWrite)
	}
	proxyCfg, errLoadProxy := config.LoadConfig(proxyPath)
	if errLoadProxy != nil {
		t.Fatal(errLoadProxy)
	}
	proxyAuths, errProxySynth := synth.Synthesize(&synthesizer.SynthesisContext{
		Config:      proxyCfg,
		Now:         time.Now(),
		IDGenerator: synthesizer.NewStableIDGenerator(),
	})
	if errProxySynth != nil || len(proxyAuths) != 2 {
		t.Fatalf("synthesize codex auths: %v, len=%d", errProxySynth, len(proxyAuths))
	}
	proxyManager := coreauth.NewManager(nil, nil, nil)
	for _, a := range proxyAuths {
		if _, errReg := proxyManager.Register(context.Background(), a); errReg != nil {
			t.Fatal(errReg)
		}
	}
	wantInheritedIndex := proxyAuths[0].EnsureIndex()
	wantExplicitEmptyIndex := proxyAuths[1].EnsureIndex()

	hProxy := &Handler{cfg: proxyCfg, configFilePath: proxyPath, authManager: proxyManager}
	routerProxy := gin.New()
	routerProxy.GET("/v8/management/config/*path", hProxy.ConfigV8)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys/codex", nil)
	routerProxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config/api-keys/codex: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var proxyCodexGroups []map[string]any
	if errDecode := json.Unmarshal(rec.Body.Bytes(), &proxyCodexGroups); errDecode != nil {
		t.Fatalf("decode codex groups: %v", errDecode)
	}
	proxyCodexKeys := proxyCodexGroups[0]["keys"].([]any)
	if got := proxyCodexKeys[0].(map[string]any)["auth_index"]; got != wantInheritedIndex {
		t.Fatalf("codex key 0 auth_index = %q, want %q", got, wantInheritedIndex)
	}
	if got := proxyCodexKeys[1].(map[string]any)["auth_index"]; got != wantExplicitEmptyIndex {
		t.Fatalf("codex key 1 auth_index = %q, want %q", got, wantExplicitEmptyIndex)
	}

	// 10. Headers retain auth_index outside of credential level
	headerYAML := `config-version: 8
port: 8317
api-keys:
  codex:
    - name: codex-group
      base-url: https://api.openai.invalid
      headers:
        auth_index: keep-group-header
      keys:
        - api-key: sk-codex-headers
          headers:
            auth_index: keep-key-header
`
	headerPath := filepath.Join(dir, "header-config.yaml")
	if errWrite := os.WriteFile(headerPath, []byte(headerYAML), 0600); errWrite != nil {
		t.Fatal(errWrite)
	}
	headerCfg, errLoadHeader := config.LoadConfig(headerPath)
	if errLoadHeader != nil {
		t.Fatal(errLoadHeader)
	}
	hHeader := &Handler{cfg: headerCfg, configFilePath: headerPath}
	routerHeader := gin.New()
	routerHeader.GET("/v8/management/config/*path", hHeader.ConfigV8)
	routerHeader.PUT("/v8/management/config/*path", hHeader.ConfigV8)

	// Fetch codex keys with auth_index injected
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys/codex", nil)
	routerHeader.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET codex with custom headers: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var headerCodexGroups []map[string]any
	if errDecode := json.Unmarshal(rec.Body.Bytes(), &headerCodexGroups); errDecode != nil {
		t.Fatal(errDecode)
	}

	// PUT codex keys back (round-trip with auth_index)
	codexBytes, _ := json.Marshal(headerCodexGroups)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/v8/management/config/api-keys/codex", strings.NewReader(string(codexBytes)))
	req.Header.Set("Content-Type", "application/json")
	routerHeader.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT codex: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Read saved config on disk: consumer option auth_index and headers auth_index MUST be intact!
	savedHeaderData, errRead := os.ReadFile(headerPath)
	if errRead != nil {
		t.Fatal(errRead)
	}
	savedHeaderStr := string(savedHeaderData)
	if !strings.Contains(savedHeaderStr, "keep-group-header") {
		t.Fatalf("group header auth_index was stripped! saved config:\n%s", savedHeaderStr)
	}
	if !strings.Contains(savedHeaderStr, "keep-key-header") {
		t.Fatalf("key header auth_index was stripped! saved config:\n%s", savedHeaderStr)
	}

	// 12. Unnormalized prefix (prefix: /team/) matches live credential with normalized prefix
	unnormalizedPrefixYAML := `config-version: 8
port: 8317
api-keys:
  codex:
    - name: codex-team
      prefix: /team/
      base-url: https://api.openai.invalid
      keys:
        - api-key: sk-codex-team
`
	prefixPath := filepath.Join(dir, "prefix-config.yaml")
	if errWrite := os.WriteFile(prefixPath, []byte(unnormalizedPrefixYAML), 0600); errWrite != nil {
		t.Fatal(errWrite)
	}
	prefixCfg, errLoadPrefix := config.LoadConfig(prefixPath)
	if errLoadPrefix != nil {
		t.Fatal(errLoadPrefix)
	}
	prefixAuths, errPrefixSynth := synth.Synthesize(&synthesizer.SynthesisContext{
		Config:      prefixCfg,
		Now:         time.Now(),
		IDGenerator: synthesizer.NewStableIDGenerator(),
	})
	if errPrefixSynth != nil || len(prefixAuths) != 1 {
		t.Fatalf("synthesize prefix auth: %v, len=%d", errPrefixSynth, len(prefixAuths))
	}
	prefixManager := coreauth.NewManager(nil, nil, nil)
	if _, errReg := prefixManager.Register(context.Background(), prefixAuths[0]); errReg != nil {
		t.Fatal(errReg)
	}
	expectedPrefixIndex := prefixAuths[0].EnsureIndex()

	hPrefix := &Handler{cfg: prefixCfg, configFilePath: prefixPath, authManager: prefixManager}
	routerPrefix := gin.New()
	routerPrefix.GET("/v8/management/config/*path", hPrefix.ConfigV8)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v8/management/config/api-keys/codex", nil)
	routerPrefix.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v8/management/config/api-keys/codex: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var prefixGroups []map[string]any
	if errDecode := json.Unmarshal(rec.Body.Bytes(), &prefixGroups); errDecode != nil {
		t.Fatal(errDecode)
	}
	prefixKey0 := prefixGroups[0]["keys"].([]any)[0].(map[string]any)
	if got := prefixKey0["auth_index"]; got != expectedPrefixIndex {
		t.Fatalf("prefix key auth_index = %q, want %q", got, expectedPrefixIndex)
	}

}
