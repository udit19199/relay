package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/udit19199/relay/internal/api"
	"github.com/udit19199/relay/internal/config"
	internalregistry "github.com/udit19199/relay/internal/registry"
	coreauth "github.com/udit19199/relay/internal/service/auth"
	"golang.org/x/crypto/bcrypt"
)

func TestConfigWritesConcurrentWithAuthFieldsPatch_Issue6559(t *testing.T) {
	authDir := t.TempDir()
	fileName := "codex-race-6559.json"
	filePath := filepath.Join(authDir, fileName)

	teamIDToken := "eyJhbGciOiJub25lIn0.eyJlbWFpbCI6ICJ1c2VyQGV4YW1wbGUuY29tIiwgImh0dHBzOi8vYXBpLm9wZW5haS5jb20vYXV0aCI6IHsiY2hhdGdwdF9wbGFuX3R5cGUiOiAidGVhbSIsICJjaGF0Z3B0X2FjY291bnRfaWQiOiAiYWNjLTEyMyJ9fQ.sig"
	initialContent := fmt.Sprintf(`{"type":"codex","email":"user@example.com","access_token":"token-initial","id_token":%q}`, teamIDToken)
	if errWrite := os.WriteFile(filePath, []byte(initialContent), 0o600); errWrite != nil {
		t.Fatalf("write auth file: %v", errWrite)
	}

	secretKey := "test-secret"
	hashedSecret, errHash := bcrypt.GenerateFromPassword([]byte(secretKey), bcrypt.MinCost)
	if errHash != nil {
		t.Fatalf("bcrypt hash failed: %v", errHash)
	}

	configPath := filepath.Join(authDir, "config.yaml")
	initialYAML := fmt.Sprintf("port: 8317\nauth-dir: %q\nremote-management:\n  secret-key: %q\n", filepath.ToSlash(authDir), string(hashedSecret))
	if errWrite := os.WriteFile(configPath, []byte(initialYAML), 0o600); errWrite != nil {
		t.Fatalf("write config file: %v", errWrite)
	}

	reg := internalregistry.GetGlobalRegistry()
	authID := fileName
	reg.UnregisterClient(authID)
	t.Cleanup(func() {
		reg.UnregisterClient(authID)
	})

	cfg := &config.Config{
		AuthDir: authDir,
		RemoteManagement: config.RemoteManagement{
			SecretKey: string(hashedSecret),
		},
	}

	service, errBuild := NewBuilder().
		WithConfig(cfg).
		WithConfigPath(configPath).
		Build()
	if errBuild != nil {
		t.Fatalf("Build() failed: %v", errBuild)
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	watcherWrapper, errWatcher := service.watcherFactory(configPath, authDir, func(newCfg *config.Config) {
		service.applyWatcherConfigUpdate(newCfg)
	})
	if errWatcher != nil {
		t.Fatalf("watcherFactory failed: %v", errWatcher)
	}
	service.watcher = watcherWrapper
	service.ensureAuthUpdateQueue(ctx)
	watcherWrapper.SetAuthUpdateQueue(service.authUpdates)
	watcherWrapper.SetConfig(service.cfg)
	t.Cleanup(func() {
		if service.authQueueStop != nil {
			service.authQueueStop()
		}
		for _, a := range service.coreManager.List() {
			if a != nil {
				reg.UnregisterClient(a.ID)
			}
		}
	})

	server := api.NewServer(service.cfg, service.coreManager, service.accessManager, service.configPath, service.serverOptions...)
	if server == nil {
		t.Fatal("NewServer() returned nil")
	}
	service.server = server
	handler := server.Handler()
	service.coreManager.RegisterExecutor(&syncTestExecutor{})

	auth := &coreauth.Auth{
		ID:       authID,
		FileName: fileName,
		Provider: "codex",
		Status:   coreauth.StatusActive,
		Metadata: map[string]any{
			"type":         "codex",
			"email":        "user@example.com",
			"access_token": "token-initial",
			"id_token":     teamIDToken,
		},
		Attributes: map[string]string{
			"plan_type": "team",
			"path":      filePath,
		},
	}
	if _, errRegister := service.coreManager.Register(ctx, auth); errRegister != nil {
		t.Fatalf("register auth: %v", errRegister)
	}

	const iterations = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			putBody := fmt.Sprintf(`%d`, i%5)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/v8/management/config/routing/retry/request-retry", strings.NewReader(putBody))
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("Authorization", "Bearer "+secretKey)
			req.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("PUT request-retry failed: status=%d body=%s", rec.Code, rec.Body.String())
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			patchBody := fmt.Sprintf(`{"name":%q,"prefix":"pfx-%d"}`, fileName, i)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPatch, "/v0/management/auth-files/fields", strings.NewReader(patchBody))
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("Authorization", "Bearer "+secretKey)
			req.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("PATCH auth-files/fields failed: status=%d body=%s", rec.Code, rec.Body.String())
				return
			}
		}
	}()

	close(start)
	wg.Wait()

	// Ensure the final persisted configuration is reloaded through the watcher pipeline
	// and verify both the patched auth prefix and final claude key model are registered.
	service.reloadConfigFromWatcher()

	finalPrefixModel := fmt.Sprintf("pfx-%d/gpt-6-astra", iterations-1)
	if !reg.ClientSupportsModel(authID, finalPrefixModel) {
		t.Fatalf("expected auth %s to support final prefixed model %q", authID, finalPrefixModel)
	}

}

func TestConfigWritesConcurrentWithConfigReloadAndAuthUpdate_Issue6559(t *testing.T) {
	authDir := t.TempDir()
	fileName := "codex-reload-race-6559.json"
	filePath := filepath.Join(authDir, fileName)

	teamIDToken := "eyJhbGciOiJub25lIn0.eyJlbWFpbCI6ICJ1c2VyQGV4YW1wbGUuY29tIiwgImh0dHBzOi8vYXBpLm9wZW5haS5jb20vYXV0aCI6IHsiY2hhdGdwdF9wbGFuX3R5cGUiOiAidGVhbSIsICJjaGF0Z3B0X2FjY291bnRfaWQiOiAiYWNjLTEyMyJ9fQ.sig"
	initialContent := fmt.Sprintf(`{"type":"codex","email":"user@example.com","access_token":"token-initial","id_token":%q}`, teamIDToken)
	if errWrite := os.WriteFile(filePath, []byte(initialContent), 0o600); errWrite != nil {
		t.Fatalf("write auth file: %v", errWrite)
	}

	secretKey := "test-secret"
	hashedSecret, errHash := bcrypt.GenerateFromPassword([]byte(secretKey), bcrypt.MinCost)
	if errHash != nil {
		t.Fatalf("bcrypt hash failed: %v", errHash)
	}

	configPath := filepath.Join(authDir, "config.yaml")
	if errWrite := os.WriteFile(configPath, []byte(fmt.Sprintf("port: 8317\nremote-management:\n  secret-key: %q\n", string(hashedSecret))), 0o600); errWrite != nil {
		t.Fatalf("write config file: %v", errWrite)
	}

	reg := internalregistry.GetGlobalRegistry()
	authID := fileName
	reg.UnregisterClient(authID)
	t.Cleanup(func() {
		reg.UnregisterClient(authID)
	})

	buildCfg := func(iter int) *config.Config {
		return &config.Config{
			AuthDir: authDir,
			RemoteManagement: config.RemoteManagement{
				SecretKey: string(hashedSecret),
			},
		}
	}

	service, errBuild := NewBuilder().
		WithConfig(buildCfg(0)).
		WithConfigPath(configPath).
		Build()
	if errBuild != nil {
		t.Fatalf("Build() failed: %v", errBuild)
	}
	t.Cleanup(func() {
		for _, a := range service.coreManager.List() {
			if a != nil {
				reg.UnregisterClient(a.ID)
			}
		}
	})

	server := api.NewServer(service.cfg, service.coreManager, service.accessManager, service.configPath, service.serverOptions...)
	if server == nil {
		t.Fatal("NewServer() returned nil")
	}
	service.server = server
	handler := server.Handler()
	service.coreManager.RegisterExecutor(&syncTestExecutor{})

	auth := &coreauth.Auth{
		ID:       authID,
		FileName: fileName,
		Provider: "codex",
		Status:   coreauth.StatusActive,
		Metadata: map[string]any{
			"type":         "codex",
			"email":        "user@example.com",
			"access_token": "token-initial",
			"id_token":     teamIDToken,
		},
		Attributes: map[string]string{
			"plan_type": "team",
			"path":      filePath,
		},
	}
	if _, errRegister := service.coreManager.Register(context.Background(), auth); errRegister != nil {
		t.Fatalf("register auth: %v", errRegister)
	}

	const iterations = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			putBody := fmt.Sprintf(`%d`, i%5)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/v8/management/config/routing/retry/request-retry", strings.NewReader(putBody))
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("Authorization", "Bearer "+secretKey)
			req.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("PUT request-retry failed: status=%d body=%s", rec.Code, rec.Body.String())
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			patchBody := fmt.Sprintf(`{"name":%q,"prefix":"pfx-%d"}`, fileName, i)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPatch, "/v0/management/auth-files/fields", strings.NewReader(patchBody))
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("Authorization", "Bearer "+secretKey)
			req.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("PATCH auth-files/fields failed: status=%d body=%s", rec.Code, rec.Body.String())
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			service.applyConfigUpdateWithAuthSynthesis(context.Background(), buildCfg(i+1), true)
		}
	}()

	close(start)
	wg.Wait()

}
