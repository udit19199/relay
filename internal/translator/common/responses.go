package common

import (
	"fmt"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/udit19199/relay/internal/util"
)

func SetResponsesToolCallIdentityDoc(doc *ojson.Doc, name, namespace, itemPath string) {
	if doc == nil {
		return
	}
	namePath := "name"
	namespacePath := "namespace"
	if itemPath != "" {
		namePath = itemPath + ".name"
		namespacePath = itemPath + ".namespace"
	}
	_ = doc.Set(namePath, name)
	if namespace != "" {
		_ = doc.Set(namespacePath, namespace)
	} else {
		_ = doc.Delete(namespacePath)
	}
}

func SetResponsesToolCallIdentity(item []byte, name, namespace, itemPath string) []byte {
	doc := ojson.NewDoc(item)
	SetResponsesToolCallIdentityDoc(doc, name, namespace, itemPath)
	return doc.Bytes()
}

func ExtractResponsesCallID(node ojson.Result) string {
	if callID := strings.TrimSpace(node.Get("call_id").String()); callID != "" {
		return callID
	}
	if toolCallID := strings.TrimSpace(node.Get("tool_call_id").String()); toolCallID != "" {
		return toolCallID
	}
	if callId := strings.TrimSpace(node.Get("callId").String()); callId != "" {
		return callId
	}
	id := strings.TrimSpace(node.Get("id").String())
	if strings.HasPrefix(id, "fco_") {
		return ""
	}
	return id
}

func NormalizeResponsesToolCallOutputs(items []ojson.Result) []ojson.Result {
	if len(items) == 0 {
		return items
	}

	normalized := make([]ojson.Result, len(items))
	copy(normalized, items)

	explicitOutputCounts := make(map[string]int)
	for _, item := range items {
		typ := item.Get("type").String()
		if typ == "function_call_output" || typ == "custom_tool_call_output" {
			if id := ExtractResponsesCallID(item); id != "" {
				explicitOutputCounts[id]++
			}
		}
	}

	var pendingCallIDs []string
	pendingCallNames := make(map[string]string)

	i := 0
	for i < len(normalized) {
		item := normalized[i]
		itemType := item.Get("type").String()

		switch itemType {
		case "function_call", "custom_tool_call":
			callID := ExtractResponsesCallID(item)
			if callID != "" {
				pendingCallIDs = append(pendingCallIDs, callID)
				name := item.Get("name").String()
				pendingCallNames[callID] = name
			}
			i++

		case "function_call_output", "custom_tool_call_output":
			start := i
			for i < len(normalized) && (normalized[i].Get("type").String() == "function_call_output" || normalized[i].Get("type").String() == "custom_tool_call_output") {
				i++
			}
			outputs := normalized[start:i]

			if len(pendingCallIDs) > 0 {
				used := make([]bool, len(outputs))
				matchedForPending := make([]int, len(pendingCallIDs))
				for idx := range matchedForPending {
					matchedForPending[idx] = -1
				}

				for pendingIdx, pendingID := range pendingCallIDs {
					for outIdx, out := range outputs {
						if !used[outIdx] && ExtractResponsesCallID(out) == pendingID {
							used[outIdx] = true
							matchedForPending[pendingIdx] = outIdx
							explicitOutputCounts[pendingID]--
							break
						}
					}
				}

				for pendingIdx, pendingID := range pendingCallIDs {
					if matchedForPending[pendingIdx] >= 0 || explicitOutputCounts[pendingID] > 0 {
						continue
					}
					expectedName := pendingCallNames[pendingID]
					if expectedName != "" {
						for outIdx, out := range outputs {
							if !used[outIdx] && ExtractResponsesCallID(out) == "" && !isCodexDelegationToolOutput(out) {
								outName := strings.TrimSpace(out.Get("name").String())
								if outName != "" && outName == expectedName {
									used[outIdx] = true
									matchedForPending[pendingIdx] = outIdx
									break
								}
							}
						}
					}
				}

				for pendingIdx := range pendingCallIDs {
					pendingID := pendingCallIDs[pendingIdx]
					if matchedForPending[pendingIdx] >= 0 || explicitOutputCounts[pendingID] > 0 {
						continue
					}
					for outIdx, out := range outputs {
						if !used[outIdx] && ExtractResponsesCallID(out) == "" && !isCodexDelegationToolOutput(out) {
							outName := strings.TrimSpace(out.Get("name").String())
							expectedName := pendingCallNames[pendingID]
							if outName == "" || expectedName == "" || outName == expectedName {
								used[outIdx] = true
								matchedForPending[pendingIdx] = outIdx
								break
							}
						}
					}
				}

				var remainingPending []string
				for pendingIdx, pendingID := range pendingCallIDs {
					outIdx := matchedForPending[pendingIdx]
					if outIdx < 0 {
						remainingPending = append(remainingPending, pendingID)
						continue
					}
					matchedOut := outputs[outIdx]
					if matchedOut.Get("call_id").String() != pendingID {
						raw := []byte(matchedOut.Raw)
						raw, _ = ojson.SetBytes(raw, "call_id", pendingID)
						normalized[start+outIdx] = util.ParseGJSONBytesNoCopy(raw)
					}
				}
				pendingCallIDs = remainingPending
			}

		default:
			i++
		}
	}

	return normalized
}

func SanitizeOrphanResponsesToolOutputsDoc(doc *ojson.Doc) bool {
	if doc == nil {
		return false
	}
	return SanitizeOrphanResponsesToolOutputsInputDoc(doc.Get("input"), func() *ojson.Doc {
		return doc
	})
}

func SanitizeOrphanResponsesToolOutputsInputDoc(inputResult ojson.Result, ensureDoc func() *ojson.Doc) bool {
	if !inputResult.IsArray() || ensureDoc == nil {
		return false
	}
	inputItems := inputResult.Array()
	if len(inputItems) == 0 {
		return false
	}

	normalizedItems := NormalizeResponsesToolCallOutputs(inputItems)

	changed := false
	pendingMissingCallIDOutputType := ""
	for i := 0; i < len(inputItems); i++ {
		item := normalizedItems[i]
		if !item.IsObject() {
			pendingMissingCallIDOutputType = ""
			continue
		}
		itemType := strings.TrimSpace(item.Get("type").String())
		if itemType == "function_call" || itemType == "custom_tool_call" {
			if ExtractResponsesCallID(item) == "" {
				pendingMissingCallIDOutputType = itemType + "_output"
			} else {
				pendingMissingCallIDOutputType = ""
			}
			continue
		}
		if itemType != "function_call_output" && itemType != "custom_tool_call_output" {
			pendingMissingCallIDOutputType = ""
			continue
		}
		if isCodexDelegationToolOutput(item) {
			pendingMissingCallIDOutputType = ""
			continue
		}
		if resolvedCallID := responsesToolOutputExplicitCallID(item); resolvedCallID != "" {
			pendingMissingCallIDOutputType = ""
			origCallID := strings.TrimSpace(inputItems[i].Get("call_id").String())
			if origCallID != resolvedCallID {
				itemPath := fmt.Sprintf("input.%d.call_id", i)
				if errSet := ensureDoc().Set(itemPath, resolvedCallID); errSet == nil {
					changed = true
				}
			}
			continue
		}
		if pendingMissingCallIDOutputType == itemType &&
			strings.TrimSpace(item.Get("name").String()) == "" &&
			strings.TrimSpace(item.Get("id").String()) == "" {
			pendingMissingCallIDOutputType = ""
			continue
		}
		pendingMissingCallIDOutputType = ""

		itemPath := fmt.Sprintf("input.%d", i)
		if setOrphanResponsesToolOutputMessageDoc(ensureDoc(), itemPath, item) {
			changed = true
		}
	}
	return changed
}

func responsesToolOutputExplicitCallID(item ojson.Result) string {
	for _, key := range []string{"call_id", "tool_call_id", "callId"} {
		val := item.Get(key)
		if val.Type == ojson.String {
			if s := strings.TrimSpace(val.String()); s != "" {
				return s
			}
		}
	}
	return ""
}

func isCodexDelegationToolOutput(item ojson.Result) bool {
	if strings.TrimSpace(item.Get("type").String()) != "function_call_output" {
		return false
	}
	if strings.TrimSpace(item.Get("namespace").String()) != "codex_app" {
		return false
	}
	switch strings.TrimSpace(item.Get("name").String()) {
	case "create_thread", "send_message_to_thread":
		return true
	default:
		return false
	}
}

func setOrphanResponsesToolOutputMessageDoc(targetDoc *ojson.Doc, itemPath string, item ojson.Result) bool {
	if targetDoc == nil {
		return false
	}
	fullText, extraParts := buildOrphanResponsesToolOutputContent(item)
	if errSet := targetDoc.SetRawBytes(itemPath, []byte(`{"type":"message","role":"user","content":[{"type":"input_text","text":""}]}`)); errSet != nil {
		return false
	}
	if errSet := targetDoc.Set(itemPath+".content.0.text", fullText); errSet != nil {
		return false
	}
	for idx, partRaw := range extraParts {
		partPath := fmt.Sprintf("%s.content.%d", itemPath, idx+1)
		if errSet := targetDoc.SetRawBytes(partPath, partRaw); errSet != nil {
			return false
		}
	}
	return true
}

func buildOrphanResponsesToolOutputContent(item ojson.Result) (string, [][]byte) {
	name := strings.TrimSpace(item.Get("name").String())
	if name == "" {
		name = "tool"
	}
	outputText, extraParts := extractOrphanResponsesToolOutputParts(item.Get("output"))
	if outputText == "" {
		outputText = "(empty)"
	}
	return "Tool output from " + name + ":\n" + outputText, extraParts
}

func extractOrphanResponsesToolOutputParts(output ojson.Result) (string, [][]byte) {
	if !output.Exists() || output.Type == ojson.Null {
		return "", nil
	}
	if output.Type == ojson.String {
		return strings.TrimSpace(output.String()), nil
	}
	if output.IsArray() {
		items := output.Array()
		parts := make([]string, 0, len(items))
		var extraParts [][]byte
		for i := 0; i < len(items); i++ {
			part := items[i]
			if part.Type == ojson.String {
				if s := strings.TrimSpace(part.String()); s != "" {
					parts = append(parts, s)
				}
				continue
			}
			if !part.IsObject() {
				continue
			}
			matchedText := false
			for _, key := range []string{"text", "input_text", "output_text"} {
				val := part.Get(key)
				if val.Type == ojson.String {
					matchedText = true
					if s := strings.TrimSpace(val.String()); s != "" {
						parts = append(parts, s)
					}
					break
				}
			}
			if !matchedText {
				if raw := strings.TrimSpace(part.Raw); raw != "" {
					extraParts = append(extraParts, []byte(raw))
				}
			}
		}
		if len(parts) > 0 || len(extraParts) > 0 {
			return strings.Join(parts, "\n"), extraParts
		}
	}
	return strings.TrimSpace(output.Raw), nil
}
