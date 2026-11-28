package helps

import (
	"github.com/MoeForge/moego/ojson"
)

// NormalizeOpenAIMaxTokensDoc normalizes max_completion_tokens to the legacy max_tokens form in place on doc.
func NormalizeOpenAIMaxTokensDoc(doc *ojson.Doc) bool {
	if doc == nil || doc.Len() == 0 {
		return false
	}

	maxTokens := doc.Get("max_tokens")
	maxCompletionTokens := doc.Get("max_completion_tokens")
	hasMaxTokens := maxTokens.Exists()
	hasMaxCompletionTokens := maxCompletionTokens.Exists()
	if !hasMaxTokens && !hasMaxCompletionTokens {
		return false
	}

	modified := false
	if hasMaxCompletionTokens && !hasMaxTokens {
		if maxCompletionTokens.Raw != "" {
			if errSet := doc.SetRaw("max_tokens", maxCompletionTokens.Raw); errSet == nil {
				modified = true
			}
		} else {
			if errSet := doc.Set("max_tokens", maxCompletionTokens.Value()); errSet == nil {
				modified = true
			}
		}
	}
	if hasMaxCompletionTokens {
		if errDel := doc.Delete("max_completion_tokens"); errDel == nil {
			modified = true
		}
	}
	return modified
}
