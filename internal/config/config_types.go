package config

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type RequestScopedErrorRule struct {
	Status      int      `yaml:"status,omitempty" json:"status,omitempty"`
	Match       []string `yaml:"match,omitempty" json:"match,omitempty"`
	MatchRegexr []string `yaml:"match-regexr,omitempty" json:"match-regexr,omitempty"`
	Action      string   `yaml:"action,omitempty" json:"action,omitempty"`
}

type ClaudeConfig struct {
	ModelLevelCooling bool `yaml:"model-level-cooling" json:"model-level-cooling"`
	ToolSearch        bool `yaml:"tool-search" json:"tool-search"`
}

const DefaultClaudeSessionDatePinDays = 7

type ClaudeHeaderDefaults struct {
	UserAgent              string   `yaml:"user-agent" json:"user-agent"`
	PackageVersion         string   `yaml:"package-version" json:"package-version"`
	RuntimeVersion         string   `yaml:"runtime-version" json:"runtime-version"`
	OS                     string   `yaml:"os" json:"os"`
	Arch                   string   `yaml:"arch" json:"arch"`
	Timeout                string   `yaml:"timeout" json:"timeout"`
	Timezone               string   `yaml:"timezone" json:"timezone"`
	StabilizeDeviceProfile *bool    `yaml:"stabilize-device-profile,omitempty" json:"stabilize-device-profile,omitempty"`
	NativeEntrypoints      []string `yaml:"native-entrypoints,omitempty" json:"native-entrypoints,omitempty"`
	AnthropicBetaStrip     []string `yaml:"anthropic-beta-strip,omitempty" json:"anthropic-beta-strip,omitempty"`
	AnthropicBetaAppend    []string `yaml:"anthropic-beta-append,omitempty" json:"anthropic-beta-append,omitempty"`
}

type CodexHeaderDefaults struct {
	UserAgent    string `yaml:"user-agent" json:"user-agent"`
	BetaFeatures string `yaml:"beta-features" json:"beta-features"`
}

type ProxyConnectionPoolConfig struct {
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`

	IdleConnTimeout string `yaml:"idle-conn-timeout,omitempty" json:"idle-conn-timeout,omitempty"`

	MaxIdleConnsPerHost *int `yaml:"max-idle-conns-per-host,omitempty" json:"max-idle-conns-per-host,omitempty"`
}

type CodexConfig struct {
	UpstreamRequestCompression         bool   `yaml:"upstream-request-compression" json:"upstream-request-compression"`
	UpstreamRequestCompressionMinBytes int    `yaml:"upstream-request-compression-min-bytes,omitempty" json:"upstream-request-compression-min-bytes,omitempty"`
	DisableCodexCloaking               bool   `yaml:"disable-codex-cloaking" json:"disable-codex-cloaking"`
	StreamBootstrapBuffering           bool   `yaml:"stream-bootstrap-buffering" json:"stream-bootstrap-buffering"`
	StreamBootstrapTimeout             string `yaml:"stream-bootstrap-timeout,omitempty" json:"stream-bootstrap-timeout,omitempty"`
	OrphanDelegationCompatibility      bool   `yaml:"orphan-delegation-compatibility" json:"orphan-delegation-compatibility"`
	ModelLevelCooling                  bool   `yaml:"model-level-cooling" json:"model-level-cooling"`
	ResponseSteering                   bool   `yaml:"response-steering" json:"response-steering"`
}

func (c *CodexConfig) RequestCompressionMinBytes() int {
	if c == nil || c.UpstreamRequestCompressionMinBytes <= 0 {
		return 1024
	}
	return c.UpstreamRequestCompressionMinBytes
}

const DefaultSignInWithChatGPTIdentifier = "CLIProxyAPI"

const DefaultCodexStreamBootstrapTimeout = 0

const maxBootstrapTimeoutSeconds = int64(math.MaxInt64 / time.Second)

func (c *CodexConfig) StreamBootstrapTimeoutDuration() time.Duration {
	if c == nil {
		return DefaultCodexStreamBootstrapTimeout
	}
	raw := strings.TrimSpace(c.StreamBootstrapTimeout)
	if raw == "" || raw == "0" || strings.EqualFold(raw, "none") || strings.EqualFold(raw, "unlimited") || strings.EqualFold(raw, "disabled") || strings.EqualFold(raw, "off") || strings.EqualFold(raw, "never") {
		return 0
	}
	if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
		return d
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs >= 0 && int64(secs) <= maxBootstrapTimeoutSeconds {
		d := time.Duration(secs) * time.Second
		if d >= 0 {
			return d
		}
	}
	return DefaultCodexStreamBootstrapTimeout
}

type PprofConfig struct {
	Enable bool   `yaml:"enable" json:"enable"`
	Addr   string `yaml:"addr" json:"addr"`
}

type KVStoreConfig struct {
	Path string `yaml:"path,omitempty" json:"path,omitempty"`
}

func (c KVStoreConfig) EffectivePath() string {
	if trimmed := strings.TrimSpace(c.Path); trimmed != "" {
		return trimmed
	}
	return DefaultKVStorePath
}

func (c KVStoreConfig) EffectivePathForAuthDir(authDir string) string {
	if trimmed := strings.TrimSpace(c.Path); trimmed != "" {
		return trimmed
	}
	baseDir := strings.TrimSpace(authDir)
	if baseDir == "" {
		baseDir = DefaultAuthDir
	}
	return filepath.Join(baseDir, DefaultKVStorePath)
}

func (cfg *Config) EffectiveKVStorePath() string {
	if cfg == nil {
		return filepath.Join(DefaultAuthDir, DefaultKVStorePath)
	}
	return cfg.KVStore.EffectivePathForAuthDir(cfg.AuthDir)
}

type RemoteManagement struct {
	SecretKey string `yaml:"secret-key"`
}

type RoutingConfig struct {
	SessionAffinityRebindOn string `yaml:"session-affinity-rebind-on,omitempty" json:"session-affinity-rebind-on,omitempty"`
}

type OAuthModelAlias struct {
	Name  string `yaml:"name" json:"name"`
	Alias string `yaml:"alias" json:"alias"`
	Fork  bool   `yaml:"fork,omitempty" json:"fork,omitempty"`

	DisplayName string `yaml:"display-name,omitempty" json:"display-name,omitempty"`

	ForceMapping bool `yaml:"force-mapping,omitempty" json:"force-mapping,omitempty"`
}

type OAuthModelSetting struct {
	Name  string `yaml:"name" json:"name"`
	Alias string `yaml:"alias,omitempty" json:"alias,omitempty"`

	MaxContextLength int `yaml:"max-context-length,omitempty" json:"max-context-length,omitempty"`
}

func (s OAuthModelSetting) GetMaxContextLength() int { return s.MaxContextLength }

func ResolveOAuthModelSetting(settings []OAuthModelSetting, modelID, metadataModelID, modelName string) *OAuthModelSetting {
	if len(settings) == 0 {
		return nil
	}
	id := strings.ToLower(strings.TrimSpace(modelID))
	metaID := strings.ToLower(strings.TrimSpace(metadataModelID))
	name := strings.ToLower(strings.TrimSpace(modelName))

	var aliasMatch *OAuthModelSetting
	var nameMatch *OAuthModelSetting

	for i := range settings {
		entry := &settings[i]
		entryName := strings.ToLower(strings.TrimSpace(entry.Name))
		if entryName == "" {
			continue
		}
		entryAlias := strings.ToLower(strings.TrimSpace(entry.Alias))

		if entryAlias != "" && id != "" && id == entryAlias {
			aliasMatch = entry
		} else if (entryAlias == "" || entryAlias == id) && (id == entryName || (metaID != "" && metaID == entryName) || (name != "" && name == entryName)) {
			nameMatch = entry
		}
	}

	if aliasMatch != nil {
		return aliasMatch
	}
	return nameMatch
}

type PayloadConfig struct {
	Default     []PayloadRule       `yaml:"default" json:"default"`
	DefaultRaw  []PayloadRule       `yaml:"default-raw" json:"default-raw"`
	Override    []PayloadRule       `yaml:"override" json:"override"`
	OverrideRaw []PayloadRule       `yaml:"override-raw" json:"override-raw"`
	Filter      []PayloadFilterRule `yaml:"filter" json:"filter"`
}

type PayloadFilterRule struct {
	Models []PayloadModelRule `yaml:"models" json:"models"`
	Params []string           `yaml:"params" json:"params"`
}

type PayloadRule struct {
	Models []PayloadModelRule `yaml:"models" json:"models"`
	Params map[string]any     `yaml:"params" json:"params"`
}

type PayloadModelRule struct {
	Name         string            `yaml:"name" json:"name"`
	Protocol     string            `yaml:"protocol" json:"protocol"`
	Headers      map[string]string `yaml:"headers" json:"headers"`
	FromProtocol string            `yaml:"from-protocol" json:"from-protocol"`
	Match        []map[string]any  `yaml:"match" json:"match"`
	NotMatch     []map[string]any  `yaml:"not-match" json:"not-match"`
	Exist        []string          `yaml:"exist" json:"exist"`
	NotExist     []string          `yaml:"not-exist" json:"not-exist"`
}
