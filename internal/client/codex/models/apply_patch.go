package models

import "strings"

type ApplyPatchCapabilityForModelFunc func(string) bool

func applyCodexClientApplyPatchCapability(entry map[string]any, id string, capability ApplyPatchCapabilityForModelFunc) {
	templateSupported := entry["apply_patch_tool_type"] == "freeform"
	entry["apply_patch_tool_type"] = nil
	supportsText := false
	hasModalities := false
	switch modalities := entry["input_modalities"].(type) {
	case []any:
		hasModalities = len(modalities) > 0
		for _, modality := range modalities {
			if modality == "text" {
				supportsText = true
			}
		}
	case []string:
		hasModalities = len(modalities) > 0
		for _, modality := range modalities {
			if modality == "text" {
				supportsText = true
			}
		}
	}
	if !supportsText && (hasModalities || entry["visibility"] == "hide") {
		return
	}
	if capability == nil {
		if templateSupported {
			entry["apply_patch_tool_type"] = "freeform"
		}
		return
	}
	if capability(strings.TrimSpace(id)) {
		entry["apply_patch_tool_type"] = "freeform"
	}
}
