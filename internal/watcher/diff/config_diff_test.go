package diff

import (
	"strings"
	"testing"

	"github.com/udit19199/relay/internal/config"
)

func TestBuildConfigChangeDetailsClientCodexEnableApplyPatch(t *testing.T) {
	oldCfg, newCfg := &config.Config{}, &config.Config{}
	newCfg.Client.Codex.EnableApplyPatch = true
	for _, tc := range []struct {
		old, new *config.Config
		want     string
	}{
		{oldCfg, newCfg, "client.codex.enable-apply-patch: false -> true"},
		{newCfg, oldCfg, "client.codex.enable-apply-patch: true -> false"},
	} {
		changes := BuildConfigChangeDetails(tc.old, tc.new)
		if len(changes) != 1 || changes[0] != tc.want {
			t.Fatalf("changes = %v, want [%s]", changes, tc.want)
		}
	}
	if changes := BuildConfigChangeDetails(newCfg, newCfg); len(changes) != 0 {
		t.Fatalf("unchanged client setting produced changes: %v", changes)
	}
}

func TestBuildConfigChangeDetailsClientCodexOptimizeMultiAgentV2(t *testing.T) {
	oldCfg, newCfg := &config.Config{}, &config.Config{}
	newCfg.Client.Codex.OptimizeMultiAgentV2 = true
	for _, tc := range []struct {
		old, new *config.Config
		want     string
	}{
		{oldCfg, newCfg, "client.codex.optimize-multi-agent-v2: false -> true"},
		{newCfg, oldCfg, "client.codex.optimize-multi-agent-v2: true -> false"},
	} {
		changes := BuildConfigChangeDetails(tc.old, tc.new)
		if len(changes) != 1 || changes[0] != tc.want {
			t.Fatalf("changes = %v, want [%s]", changes, tc.want)
		}
	}
	if changes := BuildConfigChangeDetails(newCfg, newCfg); len(changes) != 0 {
		t.Fatalf("unchanged client setting produced changes: %v", changes)
	}
}

func TestBuildConfigChangeDetailsClientCodexWebSearchResultCache(t *testing.T) {
	oldCfg, newCfg := &config.Config{}, &config.Config{}
	newCfg.Client.Codex.WebSearchResultCache = config.CodexWebSearchResultCacheConfig{
		Enabled: true,
		TTL:     "30m",
		Limit:   256,
	}
	changes := BuildConfigChangeDetails(oldCfg, newCfg)
	want := []string{
		"client.codex.web-search-result-cache.enabled: false -> true",
		"client.codex.web-search-result-cache.ttl:  -> 30m",
		"client.codex.web-search-result-cache.limit: 0 -> 256",
	}
	if len(changes) != len(want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
	for i := range want {
		if changes[i] != want[i] {
			t.Fatalf("changes[%d] = %q, want %q", i, changes[i], want[i])
		}
	}
	if unchanged := BuildConfigChangeDetails(newCfg, newCfg); len(unchanged) != 0 {
		t.Fatalf("unchanged web-search-result-cache produced changes: %v", unchanged)
	}
}

func TestBuildConfigChangeDetails(t *testing.T) {
	oldCfg := &config.Config{
		Port:    8080,
		AuthDir: "/tmp/auth-old",
		RemoteManagement: config.RemoteManagement{
			SecretKey: "old",
		},
		OAuthExcludedModels: map[string][]string{
			"providerA": {"m1"},
		},
	}

	newCfg := &config.Config{
		Port:    9090,
		AuthDir: "/tmp/auth-new",
		Codex:   config.CodexConfig{DisableCodexCloaking: true},
		RemoteManagement: config.RemoteManagement{
			SecretKey: "new",
		},
		OAuthExcludedModels: map[string][]string{
			"providerA": {"m1", "m2"},
			"providerB": {"x"},
		},
	}

	details := BuildConfigChangeDetails(oldCfg, newCfg)

	expectContains(t, details, "port: 8080 -> 9090")
	expectContains(t, details, "auth-dir: /tmp/auth-old -> /tmp/auth-new")
	expectContains(t, details, "remote-management.secret-key: updated")
	expectContains(t, details, "codex.disable-codex-cloaking: false -> true")
	expectContains(t, details, "oauth-excluded-models[providera]: updated (1 -> 2 entries)")
	expectContains(t, details, "oauth-excluded-models[providerb]: added (1 entries)")
}

func TestBuildConfigChangeDetails_NoChanges(t *testing.T) {
	cfg := &config.Config{
		Port: 8080,
	}
	if details := BuildConfigChangeDetails(cfg, cfg); len(details) != 0 {
		t.Fatalf("expected no change entries, got %v", details)
	}
}

func TestBuildConfigChangeDetails_CodexOrphanDelegationCompatibility(t *testing.T) {
	oldCfg := &config.Config{Codex: config.CodexConfig{OrphanDelegationCompatibility: false}}
	newCfg := &config.Config{Codex: config.CodexConfig{OrphanDelegationCompatibility: true}}

	changes := BuildConfigChangeDetails(oldCfg, newCfg)
	expectContains(t, changes, "codex.orphan-delegation-compatibility: false -> true")
}

func TestBuildConfigChangeDetails_NilSafe(t *testing.T) {
	if details := BuildConfigChangeDetails(nil, &config.Config{}); len(details) != 0 {
		t.Fatalf("expected empty change list when old nil, got %v", details)
	}
	if details := BuildConfigChangeDetails(&config.Config{}, nil); len(details) != 0 {
		t.Fatalf("expected empty change list when new nil, got %v", details)
	}
}

func TestBuildConfigChangeDetails_SecretsAndCounts(t *testing.T) {
	oldCfg := &config.Config{
		SDKConfig: config.SDKConfig{
			APIKeys: []string{"a"},
		},
		RemoteManagement: config.RemoteManagement{
			SecretKey: "",
		},
	}
	newCfg := &config.Config{
		SDKConfig: config.SDKConfig{
			APIKeys: []string{"a", "b", "c"},
		},
		RemoteManagement: config.RemoteManagement{
			SecretKey: "new-secret",
		},
	}

	details := BuildConfigChangeDetails(oldCfg, newCfg)
	expectContains(t, details, "api-keys count: 1 -> 3")
	expectContains(t, details, "remote-management.secret-key: created")
}

func TestBuildConfigChangeDetails_RedactsEndpointURLs(t *testing.T) {
	oldCfg := &config.Config{}
	newCfg := &config.Config{}

	details := BuildConfigChangeDetails(oldCfg, newCfg)
	joined := strings.Join(details, "\n")
	for _, sensitive := range []string{"old-user", "new-user", "old-pass", "new-pass", "old-token", "new-token", "/private", "/v1"} {
		if strings.Contains(joined, sensitive) {
			t.Fatalf("config change details leaked %q: %s", sensitive, joined)
		}
	}
}

func TestFormatProxyURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: "<none>"},
		{name: "invalid", in: "http://[::1", want: "<redacted>"},
		{name: "fullURLRedactsUserinfoAndPath", in: "http://user:pass@example.com:8080/path?x=1#frag", want: "http://example.com:8080"},
		{name: "socks5RedactsUserinfoAndPath", in: "socks5://user:pass@192.168.1.1:1080/path?x=1", want: "socks5://192.168.1.1:1080"},
		{name: "socks5HostPort", in: "socks5://proxy.example.com:1080/", want: "socks5://proxy.example.com:1080"},
		{name: "hostPortNoScheme", in: "example.com:1234/path?x=1", want: "example.com:1234"},
		{name: "relativePathRedacted", in: "/just/path", want: "<redacted>"},
		{name: "schemeAndHost", in: "https://example.com", want: "https://example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatProxyURL(tt.in); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestBuildConfigChangeDetails_RemoteManagementSecretUpdated(t *testing.T) {
	oldCfg := &config.Config{
		RemoteManagement: config.RemoteManagement{
			SecretKey: "old",
		},
	}
	newCfg := &config.Config{
		RemoteManagement: config.RemoteManagement{
			SecretKey: "new",
		},
	}

	changes := BuildConfigChangeDetails(oldCfg, newCfg)
	expectContains(t, changes, "remote-management.secret-key: updated")
}

func TestTrimStrings(t *testing.T) {
	out := trimStrings([]string{" a ", "b", "  c"})
	if len(out) != 3 || out[0] != "a" || out[1] != "b" || out[2] != "c" {
		t.Fatalf("unexpected trimmed strings: %v", out)
	}
}

func TestBuildConfigChangeDetails_KVStore(t *testing.T) {
	oldCfg := &config.Config{
		AuthDir: "/tmp/auth-a",
		KVStore: config.KVStoreConfig{
			Path: "",
		},
	}
	newCfg := &config.Config{
		AuthDir: "/tmp/auth-a",
		KVStore: config.KVStoreConfig{
			Path: " ./data/kv.db ",
		},
	}
	changes := BuildConfigChangeDetails(oldCfg, newCfg)
	expectContains(t, changes, "kv-store.path: "+oldCfg.EffectiveKVStorePath()+" -> ./data/kv.db")
	samePathTrimmed := &config.Config{
		AuthDir: "/tmp/auth-a",
		KVStore: config.KVStoreConfig{
			Path: "./data/kv.db",
		},
	}
	if unchanged := BuildConfigChangeDetails(newCfg, samePathTrimmed); len(unchanged) != 0 {
		t.Fatalf("whitespace-only path difference produced changes: %v", unchanged)
	}
}
