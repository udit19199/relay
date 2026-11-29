package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSharedUpstreamPresenceWinsOverHistoricalAliases(t *testing.T) {
	for _, value := range []string{"false", "null"} {
		t.Run(value, func(t *testing.T) {
			raw := []byte("codex: {response-steering: true}\noauth: {providers: {codex: {response-steering: true}, claude: {header-defaults: {user-agent: historical-agent, stabilize-device-profile: true}}}}\nupstream: {codex: {response-steering: " + value + "}, claude: {header-defaults: {user-agent: '', stabilize-device-profile: " + value + "}}}\n")
			for _, migrate := range []bool{false, true} {
				data, _, errNormalize := NormalizeConfigLayout(raw, migrate)
				if errNormalize != nil {
					t.Fatal(errNormalize)
				}
				cfg, errParse := ParseConfigBytes(data)
				if errParse != nil {
					t.Fatal(errParse)
				}
				if cfg.Codex.ResponseSteering || cfg.ClaudeHeaderDefaults.UserAgent != "" || cfg.AuthAutoRefreshWorkers != 0 || (cfg.ClaudeHeaderDefaults.StabilizeDeviceProfile != nil && *cfg.ClaudeHeaderDefaults.StabilizeDeviceProfile) {
					t.Fatal("historical alias overrode an explicit shared zero value")
				}
				if migrate {
					if errValidate := ValidateV8Config(data); errValidate != nil {
						t.Fatal(errValidate)
					}
				}
			}
		})
	}
}

func TestSharedUpstreamEmptyHistoricalContainers(t *testing.T) {
	for _, tc := range []struct{ historical, current string }{
		{"oauth.providers.claude.header-defaults", "upstream.claude.header-defaults"},
		{"oauth.providers.claude", "upstream.claude"},
		{"oauth.providers.xai", "upstream.xai"},
	} {
		for _, value := range []string{"{}", "null"} {
			t.Run(tc.historical+"/"+value, func(t *testing.T) {
				var root, empty yaml.Node
				root.Kind, root.Tag = yaml.MappingNode, "!!map"
				if errDecode := yaml.Unmarshal([]byte(value), &empty); errDecode != nil {
					t.Fatal(errDecode)
				}
				setYAMLPath(&root, tc.historical, empty.Content[0])
				raw, errMarshal := yaml.Marshal(&root)
				if errMarshal != nil {
					t.Fatal(errMarshal)
				}
				migrated, _, errMigrate := NormalizeConfigLayout(raw, true)
				if errMigrate != nil {
					t.Fatal(errMigrate)
				}
				if errValidate := ValidateV8Config(migrated); errValidate != nil {
					t.Fatal(errValidate)
				}
				var doc yaml.Node
				if errDecode := yaml.Unmarshal(migrated, &doc); errDecode != nil {
					t.Fatal(errDecode)
				}
				if yamlPath(doc.Content[0], tc.historical) != nil || yamlPath(doc.Content[0], tc.current) == nil {
					t.Fatal("empty historical provider container was not migrated")
				}
			})
		}
	}
}
