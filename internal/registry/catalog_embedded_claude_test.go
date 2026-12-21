package registry

import (
	"encoding/json"
	"testing"
)

func TestPublishCatalogBytesKeepsEmbeddedClaudeModelsMissingRemotely(t *testing.T) {
	var remote staticModelsJSON
	if err := json.Unmarshal(embeddedModelsJSON, &remote); err != nil {
		t.Fatal(err)
	}
	kept := make([]*ModelInfo, 0, len(remote.Claude))
	for _, model := range remote.Claude {
		if model.ID != "claude-opus-5-6" && model.ID != "claude-sonnet-5-6" {
			kept = append(kept, model)
		}
	}
	remote.Claude = kept
	data, err := json.Marshal(&remote)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publishCatalogBytes(data); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, model := range GetClaudeModels() {
		ids[model.ID] = true
	}
	if !ids["claude-opus-5-6"] || !ids["claude-sonnet-5-6"] {
		t.Fatalf("published catalog dropped embedded models: opus=%v sonnet=%v", ids["claude-opus-5-6"], ids["claude-sonnet-5-6"])
	}
	_, _ = publishCatalogBytes(embeddedModelsJSON)
}
