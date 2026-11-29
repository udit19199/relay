package relaycli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/udit19199/relay/internal/config"
)

func TestCreateConfigTemplateIsValidV8(t *testing.T) {
	dir := t.TempDir()
	p := paths{
		config:        filepath.Join(dir, "config.yaml"),
		managementKey: filepath.Join(dir, "management.key"),
		auths:         filepath.Join(dir, "auths"),
	}
	if err := createConfig(p, defaultPort); err != nil {
		t.Fatalf("createConfig() error = %v", err)
	}
	data, err := os.ReadFile(p.config)
	if err != nil {
		t.Fatalf("ReadFile(config) error = %v", err)
	}
	if strings.Contains(string(data), "host:") {
		t.Fatalf("generated config contains stale server.host:\n%s", data)
	}
	if err = config.ValidateV8Config(data); err != nil {
		t.Fatalf("ValidateV8Config() error = %v\nconfig:\n%s", err, data)
	}
}
