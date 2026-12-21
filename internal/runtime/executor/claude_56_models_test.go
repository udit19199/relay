package executor

import (
	"strings"
	"testing"
)

func TestClaude56ModelsShareThe55RequestShape(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-opus-5-6[1m]", "claude-sonnet-5-6", "claude-sonnet-5-6[1m]"} {
		if isClaudeSonnet5Model(model) {
			t.Fatalf("isClaudeSonnet5Model(%q) = true, want false", model)
		}
		if !isClaudePreservedThinkingModel(model) || !claudeModelUsesProgressDisplay(model) || !claudeModelHasPerTurnEffort(model) {
			t.Fatalf("%q missing preserved thinking, progress display or per-turn effort", model)
		}
		if claudeThinkingTypeAcceptsBlockBinding(model, "enabled") {
			t.Fatalf("%q accepts block binding on enabled thinking, want adaptive only", model)
		}
		betas := claudeCodeCLIBetas([]byte(`{"model":"`+model+`"}`), nil, false)
		if !strings.Contains(betas, "mid-conversation-tool-changes-2026-07-01") {
			t.Fatalf("claudeCodeCLIBetas for %s missing mid-conversation-tool-changes, got: %s", model, betas)
		}
	}
}
