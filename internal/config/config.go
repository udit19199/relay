package config

type Config struct {
	Models ModelCatalogs `yaml:"models" json:"models"`

	SDKConfig `yaml:",inline"`
	Port      int `yaml:"port" json:"-"`

	SourceHash string `yaml:"-" json:"-"`

	RemoteManagement RemoteManagement `yaml:"remote-management" json:"-"`

	AuthDir string `yaml:"auth-dir" json:"-"`

	Debug bool `yaml:"debug" json:"debug"`

	Pprof PprofConfig `yaml:"pprof" json:"pprof"`

	KVStore KVStoreConfig `yaml:"kv-store" json:"kv-store"`

	RequestRetry     int `yaml:"request-retry" json:"request-retry"`
	MaxRetryInterval int `yaml:"max-retry-interval" json:"max-retry-interval"`

	Routing RoutingConfig `yaml:"routing" json:"routing"`

	ProxyPoolPublisher uint64 `yaml:"-" json:"-"`

	ProxyPoolGeneration uint64 `yaml:"-" json:"-"`

	Codex CodexConfig `yaml:"codex" json:"codex"`

	CodexHeaderDefaults CodexHeaderDefaults `yaml:"codex-header-defaults" json:"codex-header-defaults"`

	Claude ClaudeConfig `yaml:"claude" json:"claude"`

	ClaudeHeaderDefaults ClaudeHeaderDefaults `yaml:"claude-header-defaults" json:"claude-header-defaults"`

	OAuthExcludedModels map[string][]string `yaml:"oauth-excluded-models,omitempty" json:"oauth-excluded-models,omitempty"`

	OAuthModelAlias map[string][]OAuthModelAlias `yaml:"oauth-model-alias,omitempty" json:"oauth-model-alias,omitempty"`

	OAuthRequestScopedErrors map[string][]RequestScopedErrorRule `yaml:"oauth-request-scoped-errors,omitempty" json:"oauth-request-scoped-errors,omitempty"`

	OAuthSettings map[string][]OAuthModelSetting `yaml:"oauth-settings,omitempty" json:"oauth-settings,omitempty"`

	Payload PayloadConfig `yaml:"payload" json:"payload"`
}
