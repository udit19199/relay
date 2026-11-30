package thinking

import (
	"strings"
	"sync"

	"github.com/MoeForge/moego/ojson"
	log "github.com/sirupsen/logrus"
	"github.com/udit19199/relay/internal/registry"
	"github.com/udit19199/relay/internal/util"
)

var providerAppliersMu sync.RWMutex

var nativeProviderAppliers = map[string]ProviderApplier{
	"claude": nil,
	"openai": nil,
	"codex":  nil,
	"xai":    nil,
}

func GetProviderApplier(provider string) ProviderApplier {
	provider = normalizedProviderName(provider)
	if provider == "" {
		return nil
	}
	providerAppliersMu.RLock()
	defer providerAppliersMu.RUnlock()
	if nativeApplier, okNative := nativeProviderAppliers[provider]; okNative {
		return nativeApplier
	}
	return nil
}

func resolveProviderApplier(providerFormat string) ProviderApplier {
	return GetProviderApplier(providerFormat)
}

func RegisterProvider(name string, applier ProviderApplier) {
	name = normalizedProviderName(name)
	if name == "" {
		return
	}
	providerAppliersMu.Lock()
	defer providerAppliersMu.Unlock()
	nativeProviderAppliers[name] = applier
}

func normalizedProviderName(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}

func IsUserDefinedModel(modelInfo *registry.ModelInfo) bool {
	if modelInfo == nil {
		return true
	}
	return modelInfo.UserDefined
}

func ApplyThinking(body []byte, model string, fromFormat string, toFormat string, providerKey string) ([]byte, error) {
	summaryConfig := ExtractSummaryConfig(body, toFormat)
	return applyThinking(body, nil, model, fromFormat, toFormat, providerKey, nil, false, summaryConfig)
}

func ApplyThinkingDoc(doc *ojson.Doc, model, fromFormat, toFormat, providerKey string) error {
	if doc == nil {
		return nil
	}
	summaryConfig := ExtractSummaryConfigDoc(doc, toFormat)
	_, err := applyThinkingDocCore(doc, doc.Len() > 0, nil, model, fromFormat, toFormat, providerKey, nil, false, summaryConfig)
	return err
}

func ApplyThinkingWithSummary(body []byte, model string, fromFormat string, toFormat string, providerKey string, summaryConfig SummaryConfig) ([]byte, error) {
	return applyThinking(body, nil, model, fromFormat, toFormat, providerKey, nil, false, summaryConfig)
}

func ApplyThinkingWithSummaryDoc(doc *ojson.Doc, model, fromFormat, toFormat, providerKey string, summaryConfig SummaryConfig) error {
	if doc == nil {
		return nil
	}
	_, err := applyThinkingDocCore(doc, doc.Len() > 0, nil, model, fromFormat, toFormat, providerKey, nil, false, summaryConfig)
	return err
}

func ApplyThinkingWithSourceAndSummary(body, sourceBody []byte, model, fromFormat, toFormat, providerKey string, summaryConfig SummaryConfig) ([]byte, error) {
	return applyThinking(body, sourceBody, model, fromFormat, toFormat, providerKey, nil, false, summaryConfig)
}

func ApplyThinkingWithFallbackModelInfoAndSummary(body, sourceBody []byte, model, fromFormat, toFormat, providerKey string, fallbackModelInfo *registry.ModelInfo, summaryConfig SummaryConfig) ([]byte, error) {
	return applyThinking(body, sourceBody, model, fromFormat, toFormat, providerKey, fallbackModelInfo, false, summaryConfig)
}

func ApplyThinkingWithFallbackModelInfoAndSummaryDoc(doc *ojson.Doc, sourceBody []byte, model, fromFormat, toFormat, providerKey string, fallbackModelInfo *registry.ModelInfo, summaryConfig SummaryConfig) error {
	if doc == nil {
		return nil
	}
	_, err := applyThinkingDocCore(doc, doc.Len() > 0, sourceBody, model, fromFormat, toFormat, providerKey, fallbackModelInfo, false, summaryConfig)
	return err
}

func ApplyThinkingWithModelInfo(body, sourceBody []byte, model string, fromFormat string, toFormat string, providerKey string, modelInfo *registry.ModelInfo) ([]byte, error) {
	summaryConfig := ExtractSummaryConfig(sourceBody, fromFormat)
	if len(sourceBody) == 0 {
		summaryConfig = ExtractSummaryConfig(body, toFormat)
	}
	return ApplyThinkingWithModelInfoAndSummary(body, sourceBody, model, fromFormat, toFormat, providerKey, modelInfo, summaryConfig)
}

func ApplyThinkingWithModelInfoAndSummary(body, sourceBody []byte, model string, fromFormat string, toFormat string, providerKey string, modelInfo *registry.ModelInfo, summaryConfig SummaryConfig) ([]byte, error) {
	return applyThinking(body, sourceBody, model, fromFormat, toFormat, providerKey, modelInfo, true, summaryConfig)
}

func ApplyThinkingWithModelInfoAndSummaryDoc(doc *ojson.Doc, sourceBody []byte, model string, fromFormat string, toFormat string, providerKey string, modelInfo *registry.ModelInfo, summaryConfig SummaryConfig) error {
	if doc == nil {
		return nil
	}
	_, err := applyThinkingDocCore(doc, doc.Len() > 0, sourceBody, model, fromFormat, toFormat, providerKey, modelInfo, true, summaryConfig)
	return err
}

func applyThinking(body, sourceBody []byte, model string, fromFormat string, toFormat string, providerKey string, resolvedModelInfo *registry.ModelInfo, modelInfoResolved bool, summaryConfig SummaryConfig) ([]byte, error) {
	docValid := len(body) > 0 && ojson.ValidBytes(body)
	doc := ojson.NewDoc(body)
	modified, err := applyThinkingDocCore(doc, docValid, sourceBody, model, fromFormat, toFormat, providerKey, resolvedModelInfo, modelInfoResolved, summaryConfig)
	if !modified {
		return body, err
	}
	return doc.Bytes(), err
}

func applyThinkingDocCore(doc *ojson.Doc, docValid bool, sourceBody []byte, model string, fromFormat string, toFormat string, providerKey string, resolvedModelInfo *registry.ModelInfo, modelInfoResolved bool, summaryConfig SummaryConfig) (bool, error) {
	if doc == nil {
		return false, nil
	}
	modified := false
	providerFormat := strings.ToLower(strings.TrimSpace(toFormat))
	if providerFormat == "openai-response" {
		providerFormat = "codex"
	}
	providerKey = strings.ToLower(strings.TrimSpace(providerKey))
	if providerKey == "" {
		providerKey = providerFormat
	}
	fromFormat = strings.ToLower(strings.TrimSpace(fromFormat))
	if fromFormat == "" {
		fromFormat = providerFormat
	}
	suffixResult := ParseSuffix(model)
	baseModel := suffixResult.ModelName
	modelInfo := resolvedModelInfo
	if !modelInfoResolved {
		if lookedUp := registry.LookupModelInfo(baseModel, providerKey); lookedUp != nil {
			modelInfo = lookedUp
		}
	}

	var sourceConfig ThinkingConfig
	if isResponsesFormat(fromFormat) {
		if len(sourceBody) > 0 {
			sourceConfig = extractCodexUsageConfig(sourceBody)
		} else {
			sourceConfig = extractCodexUsageConfigDoc(doc, docValid)
		}
	}
	responseTarget := providerFormat == "codex" || providerFormat == "xai"
	supportsUpdates := modelInfo != nil && modelInfo.SupportConfigurationUpdate
	if responseTarget && !supportsUpdates {
		if stripConfigurationUpdatesDoc(doc, docValid) {
			modified = true
		}
	}
	nativeResponses := responseTarget && isResponsesFormat(fromFormat) && supportsUpdates

	applier := resolveProviderApplier(providerFormat)
	if applier == nil {
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    model,
		}).Debug("thinking: unknown provider, passthrough |")
		return modified, nil
	}

	if !suffixResult.HasSuffix && len(sourceBody) > 0 && isResponsesFormat(fromFormat) && !docValid && hasThinkingConfig(extractConfigurationUpdateConfig(sourceBody)) {
		return modified, nil
	}
	if nativeResponses && !suffixResult.HasSuffix {
		if log.IsLevelEnabled(log.DebugLevel) && (modelInfo.Thinking != nil || modelInfo.UserDefined) {
			if config := extractCodexUsageConfigDoc(doc, docValid); hasThinkingConfig(config) {
				fields := log.Fields{
					"provider": providerFormat,
					"model":    modelInfo.ID,
					"mode":     config.Mode,
					"budget":   config.Budget,
					"level":    config.Level,
				}
				if baseline := extractCodexConfigFromGetter(doc.Get); baseline.Mode == ModeLevel {
					fields["baseline_level"] = baseline.Level
				}
				entry := log.WithFields(fields)
				entry.Debug("thinking: original config from request |")
				entry.Debug("thinking: processed config to apply |")
			}
		}
		return modified, nil
	}
	if fromFormat == "claude" && providerFormat == "claude" && !suffixResult.HasSuffix && (!docValid || !doc.Get("thinking").Exists()) {
		if applySummaryConfigForProviderDoc(doc, docValid, providerFormat, baseModel, providerKey, modelInfo, summaryConfig) {
			modified = true
		}
		return modified, nil
	}
	if IsUserDefinedModel(modelInfo) {
		userMod, errUser := applyUserDefinedModelDoc(doc, docValid, modelInfo, fromFormat, providerFormat, providerKey, suffixResult, sourceConfig, nativeResponses, summaryConfig)
		return modified || userMod, errUser
	}
	if modelInfo.Thinking == nil {
		config := extractThinkingConfigDoc(doc, docValid, providerFormat)
		if hasThinkingConfig(config) || summaryConfig.Mode != SummaryUnspecified {
			log.WithFields(log.Fields{
				"model":    baseModel,
				"provider": providerFormat,
			}).Debug("thinking: model does not support thinking, stripping config |")
			if responseTarget {
				if stripResponsesEffortDoc(doc, docValid) {
					modified = true
				}
				return modified, nil
			}
			if docValid && stripThinkingFieldsDoc(doc, providerFormat) {
				modified = true
			}
			return modified, nil
		}
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    baseModel,
		}).Debug("thinking: model does not support thinking, passthrough |")
		return modified, nil
	}

	var config ThinkingConfig
	if suffixResult.HasSuffix {
		config = parseSuffixToConfig(suffixResult.RawSuffix, providerFormat, model)
		if !hasThinkingConfig(config) && !nativeResponses && strings.TrimSpace(suffixResult.RawSuffix) != "" && !strings.EqualFold(strings.TrimSpace(modelInfo.ID), strings.TrimSpace(model)) {
			config = ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(strings.TrimSpace(suffixResult.RawSuffix))}
		}
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    model,
			"mode":     config.Mode,
			"budget":   config.Budget,
			"level":    config.Level,
		}).Debug("thinking: config from model suffix |")
	} else {
		config = sourceConfig
		if !hasThinkingConfig(config) && modelInfoResolved && len(sourceBody) > 0 {
			config = extractSourceThinkingConfig(sourceBody, fromFormat)
		}
		if !hasThinkingConfig(config) {
			config = extractThinkingConfigDoc(doc, docValid, providerFormat)
		}
		if !hasThinkingConfig(config) && fromFormat != providerFormat {
			config = extractThinkingConfigDoc(doc, docValid, fromFormat)
		}
		if hasThinkingConfig(config) {
			log.WithFields(log.Fields{
				"provider": providerFormat,
				"model":    modelInfo.ID,
				"mode":     config.Mode,
				"budget":   config.Budget,
				"level":    config.Level,
			}).Debug("thinking: original config from request |")
		}
	}

	if !hasThinkingConfig(config) {
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    modelInfo.ID,
		}).Debug("thinking: no config found, passthrough |")
		if nativeResponses {
			return modified, nil
		}
		if modelInfoResolved && providerFormat == "claude" && fromFormat != providerFormat && ExtractSummaryConfig(sourceBody, fromFormat).Mode == SummaryEnabled {
			if stripInferredClaudeSummaryActivationDoc(doc, docValid, modelInfo) {
				modified = true
			}
		}
		if applySummaryConfigForProviderDoc(doc, docValid, providerFormat, baseModel, providerKey, modelInfo, summaryConfig) {
			modified = true
		}
		return modified, nil
	}
	if modelInfoResolved && config.Mode == ModeLevel && modelInfo != nil && modelInfo.Thinking != nil && shouldMapConfiguredHighIntent(fromFormat, providerFormat, modelInfo) {
		config.Level = mapConfiguredHighIntent(config.Level, modelInfo)
	}

	validated, err := ValidateConfig(config, modelInfo, fromFormat, providerFormat, suffixResult.HasSuffix)
	if err != nil {
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    modelInfo.ID,
			"error":    err.Error(),
		}).Warn("thinking: validation failed |")
		return modified, err
	}

	if validated == nil {
		log.WithFields(log.Fields{
			"provider": providerFormat,
			"model":    modelInfo.ID,
		}).Warn("thinking: ValidateConfig returned nil config without error, passthrough |")
		return modified, nil
	}

	log.WithFields(log.Fields{
		"provider": providerFormat,
		"model":    modelInfo.ID,
		"mode":     validated.Mode,
		"budget":   validated.Budget,
		"level":    validated.Level,
	}).Debug("thinking: processed config to apply |")

	appliedMod, errApply := invokeProviderApplierOnDoc(applier, doc, &docValid, *validated, modelInfo)
	if appliedMod {
		modified = true
	}
	if errApply != nil {
		return modified, errApply
	}
	if thinkingIsFullyDisabled(*validated) || nativeResponses {
		return modified, nil
	}
	if providerFormat == "claude" && thinkingRequestedOff(config) {
		if doc.Get("thinking.block_binding").Exists() && util.DeleteJSONDocIfExists(doc, "thinking.block_binding") == nil {
			modified = true
		}
		summaryConfig = SummaryConfig{Mode: SummaryDisabled}
	}
	if applySummaryConfigForProviderDoc(doc, docValid, providerFormat, baseModel, providerKey, modelInfo, summaryConfig) {
		modified = true
	}
	return modified, nil
}

func invokeProviderApplierOnDoc(applier ProviderApplier, doc *ojson.Doc, docValid *bool, config ThinkingConfig, modelInfo *registry.ModelInfo) (bool, error) {
	if docApplier, ok := applier.(ProviderDocApplier); ok {
		if !*docValid {
			*doc = *ojson.NewDoc([]byte("{}"))
			*docValid = true
		}
		if errApply := docApplier.ApplyDoc(doc, config, modelInfo); errApply != nil {
			return false, errApply
		}
		return true, nil
	}
	raw := doc.Bytes()
	applied, errApply := applier.Apply(raw, config, modelInfo)
	if errApply != nil {
		return false, errApply
	}
	*doc = *ojson.NewDoc(applied)
	*docValid = len(applied) > 0 && ojson.ValidBytes(applied)
	return true, nil
}

func thinkingIsFullyDisabled(config ThinkingConfig) bool {
	return config.Mode == ModeNone && config.Budget == 0 && config.Level == ""
}

func thinkingRequestedOff(config ThinkingConfig) bool {
	return config.Mode == ModeNone || (config.Mode == ModeBudget && config.Budget == 0)
}

func shouldMapConfiguredHighIntent(fromFormat, toFormat string, modelInfo *registry.ModelInfo) bool {
	fromFormat = strings.ToLower(strings.TrimSpace(fromFormat))
	toFormat = strings.ToLower(strings.TrimSpace(toFormat))
	if fromFormat != toFormat {
		return true
	}
	if modelInfo == nil {
		return false
	}
	modelType := strings.ToLower(strings.TrimSpace(modelInfo.Type))
	return modelType != "" && !isSameProviderFamily(toFormat, modelType)
}

func mapConfiguredHighIntent(level ThinkingLevel, modelInfo *registry.ModelInfo) ThinkingLevel {
	if modelInfo == nil || modelInfo.Thinking == nil || len(modelInfo.Thinking.Levels) == 0 {
		return level
	}
	level = ThinkingLevel(strings.ToLower(strings.TrimSpace(string(level))))
	var candidates []ThinkingLevel
	switch level {
	case LevelXHigh:
		candidates = []ThinkingLevel{LevelXHigh, LevelMax, LevelHigh}
	case LevelMax:
		candidates = []ThinkingLevel{LevelMax, LevelXHigh, LevelHigh}
	default:
		return level
	}
	for _, candidate := range candidates {
		if isLevelSupported(string(candidate), modelInfo.Thinking.Levels) {
			return candidate
		}
	}
	return level
}

func extractSourceThinkingConfig(body []byte, provider string) ThinkingConfig {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "openai-response" {
		return extractCodexConfig(body)
	}
	return extractThinkingConfig(body, provider)
}

func parseSuffixToConfig(rawSuffix, provider, model string) ThinkingConfig {
	if mode, ok := ParseSpecialSuffix(rawSuffix); ok {
		switch mode {
		case ModeNone:
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		case ModeAuto:
			return ThinkingConfig{Mode: ModeAuto, Budget: -1}
		}
	}

	if level, ok := ParseLevelSuffix(rawSuffix); ok {
		return ThinkingConfig{Mode: ModeLevel, Level: level}
	}

	if budget, ok := ParseNumericSuffix(rawSuffix); ok {
		if budget == 0 {
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		}
		return ThinkingConfig{Mode: ModeBudget, Budget: budget}
	}

	log.WithFields(log.Fields{
		"provider":   provider,
		"model":      model,
		"raw_suffix": rawSuffix,
	}).Debug("thinking: unknown suffix format, treating as no config |")
	return ThinkingConfig{}
}

func applyUserDefinedModelDoc(doc *ojson.Doc, docValid bool, modelInfo *registry.ModelInfo, fromFormat, toFormat, providerKey string, suffixResult SuffixResult, sourceConfig ThinkingConfig, nativeResponses bool, summaryConfig SummaryConfig) (bool, error) {
	modelID := ""
	if modelInfo != nil {
		modelID = modelInfo.ID
	} else {
		modelID = suffixResult.ModelName
	}

	var config ThinkingConfig
	if suffixResult.HasSuffix {
		config = parseSuffixToConfig(suffixResult.RawSuffix, toFormat, modelID)
		log.WithFields(log.Fields{
			"provider": toFormat,
			"model":    modelID,
			"mode":     config.Mode,
			"budget":   config.Budget,
			"level":    config.Level,
		}).Debug("thinking: config from model suffix |")
	} else {
		config = sourceConfig
		if !hasThinkingConfig(config) {
			config = extractThinkingConfigDoc(doc, docValid, fromFormat)
		}
		if !hasThinkingConfig(config) && fromFormat != toFormat {
			config = extractThinkingConfigDoc(doc, docValid, toFormat)
		}
		if hasThinkingConfig(config) {
			log.WithFields(log.Fields{
				"provider": toFormat,
				"model":    modelID,
				"mode":     config.Mode,
				"budget":   config.Budget,
				"level":    config.Level,
			}).Debug("thinking: original config from request |")
		}
	}

	if !hasThinkingConfig(config) {
		log.WithFields(log.Fields{
			"model":    modelID,
			"provider": toFormat,
		}).Debug("thinking: user-defined model, passthrough (no config) |")
		return applySummaryConfigForProviderDoc(doc, docValid, toFormat, modelID, providerKey, modelInfo, summaryConfig), nil
	}

	applier := resolveProviderApplier(toFormat)
	if applier == nil {
		log.WithFields(log.Fields{
			"model":    modelID,
			"provider": toFormat,
		}).Debug("thinking: user-defined model, passthrough (unknown provider) |")
		return false, nil
	}

	config = normalizeUserDefinedConfig(config, fromFormat, toFormat)
	log.WithFields(log.Fields{
		"provider": toFormat,
		"model":    modelID,
		"mode":     config.Mode,
		"budget":   config.Budget,
		"level":    config.Level,
	}).Debug("thinking: processed config to apply |")
	modified, err := invokeProviderApplierOnDoc(applier, doc, &docValid, config, modelInfo)
	if err != nil {
		return modified, err
	}
	if thinkingIsFullyDisabled(config) || nativeResponses {
		return modified, nil
	}
	if applySummaryConfigForProviderDoc(doc, docValid, toFormat, modelID, providerKey, modelInfo, summaryConfig) {
		modified = true
	}
	return modified, nil
}

func normalizeUserDefinedConfig(config ThinkingConfig, fromFormat, toFormat string) ThinkingConfig {
	if config.Mode != ModeLevel {
		return config
	}
	if toFormat == "claude" {
		return config
	}
	if !isBudgetCapableProvider(toFormat) {
		return config
	}
	budget, ok := ConvertLevelToBudget(string(config.Level))
	if !ok {
		return config
	}
	config.Mode = ModeBudget
	config.Budget = budget
	config.Level = ""
	return config
}

func extractThinkingConfig(body []byte, provider string) ThinkingConfig {
	if len(body) == 0 || !ojson.ValidBytes(body) {
		return ThinkingConfig{}
	}
	return extractThinkingConfigFromGetter(func(path string) ojson.Result {
		return ojson.GetBytesNoCopy(body, path)
	}, provider)
}

func extractThinkingConfigDoc(doc *ojson.Doc, docValid bool, provider string) ThinkingConfig {
	if doc == nil || !docValid {
		return ThinkingConfig{}
	}
	return extractThinkingConfigFromGetter(doc.Get, provider)
}

func extractThinkingConfigFromGetter(get func(string) ojson.Result, provider string) ThinkingConfig {
	switch provider {
	case "claude":
		return extractClaudeConfigFromGetter(get)
	case "interactions":
		return extractInteractionsConfigFromGetter(get)
	case "openai":
		return extractOpenAIConfigFromGetter(get)
	case "codex", "xai":
		return extractCodexConfigFromGetter(get)
	default:
		return ThinkingConfig{}
	}
}

func hasThinkingConfig(config ThinkingConfig) bool {
	return config.Mode != ModeBudget || config.Budget != 0 || config.Level != ""
}

func ExtractReasoningEffort(body []byte, provider, model string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if isResponsesFormat(provider) {
		if effort := reasoningEffortFromConfig(extractConfigurationUpdateConfig(body)); effort != "" {
			return effort
		}
	}
	if effort := reasoningEffortFromSuffix(ParseSuffix(model)); effort != "" {
		return effort
	}

	config := extractThinkingConfigForUsage(body, provider)
	if !hasThinkingConfig(config) {
		switch provider {
		case "openai-response":
			config = extractCodexUsageConfig(body)
		case "openai":
			config = extractCodexUsageConfig(body)
		}
	}
	return reasoningEffortFromConfig(config)
}

func ExtractTranslatedReasoningEffort(body []byte, provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	config := extractThinkingConfigForUsage(body, provider)
	if !hasThinkingConfig(config) {
		switch provider {
		case "openai", "openai-response":
			config = extractCodexUsageConfig(body)
			if !hasThinkingConfig(config) {
				config = extractOpenAIConfig(body)
			}
		}
	}
	return reasoningEffortFromConfig(config)
}

func extractThinkingConfigForUsage(body []byte, provider string) ThinkingConfig {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "codex", "xai", "openai-response":
		return extractCodexUsageConfig(body)
	case "claude":
		if ojson.GetBytesNoCopy(body, "thinking.type").String() == "between_tools" {
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		}
		config := extractThinkingConfig(body, provider)
		if config.Mode == ModeNone && hasThinkingConfig(config) {
			return config
		}
		if directive := extractClaudeEffortDirectiveConfig(body); hasThinkingConfig(directive) {
			return directive
		}
		return config
	default:
		return extractThinkingConfig(body, provider)
	}
}

func reasoningEffortFromSuffix(suffix SuffixResult) string {
	if !suffix.HasSuffix {
		return ""
	}
	return reasoningEffortFromConfig(parseSuffixToConfig(suffix.RawSuffix, "", suffix.ModelName))
}

func reasoningEffortFromConfig(config ThinkingConfig) string {
	if !hasThinkingConfig(config) {
		return ""
	}
	switch config.Mode {
	case ModeNone:
		return string(LevelNone)
	case ModeAuto:
		return string(LevelAuto)
	case ModeLevel:
		return strings.ToLower(strings.TrimSpace(string(config.Level)))
	case ModeBudget:
		level, ok := ConvertBudgetToLevel(config.Budget)
		if !ok {
			return ""
		}
		return level
	default:
		return ""
	}
}

func extractClaudeConfigFromGetter(get func(string) ojson.Result) ThinkingConfig {
	thinkingType := get("thinking.type").String()
	if thinkingType == "disabled" {
		return ThinkingConfig{Mode: ModeNone, Budget: 0}
	}
	if !get("thinking").Exists() || thinkingType == "adaptive" || thinkingType == "auto" {
		if effort := get("output_config.effort"); effort.Exists() && effort.Type == ojson.String {
			value := strings.ToLower(strings.TrimSpace(effort.String()))
			if value == "" {
				return ThinkingConfig{}
			}
			switch value {
			case "none":
				return ThinkingConfig{Mode: ModeNone, Budget: 0}
			case "auto":
				return ThinkingConfig{Mode: ModeAuto, Budget: -1}
			default:
				return ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(value)}
			}
		}
		return ThinkingConfig{}
	}

	if budget := get("thinking.budget_tokens"); budget.Exists() {
		value := int(budget.Int())
		switch value {
		case 0:
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		case -1:
			return ThinkingConfig{Mode: ModeAuto, Budget: -1}
		default:
			return ThinkingConfig{Mode: ModeBudget, Budget: value}
		}
	}

	if thinkingType == "enabled" {
		if effort := get("output_config.effort"); effort.Exists() && effort.Type == ojson.String {
			value := strings.ToLower(strings.TrimSpace(effort.String()))
			if value != "" {
				switch value {
				case "none":
					return ThinkingConfig{Mode: ModeNone, Budget: 0}
				case "auto":
					return ThinkingConfig{Mode: ModeAuto, Budget: -1}
				default:
					return ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(value)}
				}
			}
		}
		return ThinkingConfig{Mode: ModeAuto, Budget: -1}
	}

	return ThinkingConfig{}
}

func extractInteractionsConfigFromGetter(get func(string) ojson.Result) ThinkingConfig {
	for _, path := range []string{
		"generation_config.thinking_level",
		"generation_config.thinkingLevel",
		"generation_config.thinking_config.thinking_level",
		"generation_config.thinking_config.thinkingLevel",
		"generation_config.thinkingConfig.thinking_level",
		"generation_config.thinkingConfig.thinkingLevel",
	} {
		level := get(path)
		if !level.Exists() {
			continue
		}
		value := strings.ToLower(strings.TrimSpace(level.String()))
		switch value {
		case "none":
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		case "auto":
			return ThinkingConfig{Mode: ModeAuto, Budget: -1}
		default:
			return ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(value)}
		}
	}

	for _, path := range []string{
		"generation_config.thinking_budget",
		"generation_config.thinkingBudget",
		"generation_config.thinking_config.thinking_budget",
		"generation_config.thinking_config.thinkingBudget",
		"generation_config.thinkingConfig.thinking_budget",
		"generation_config.thinkingConfig.thinkingBudget",
	} {
		budget := get(path)
		if !budget.Exists() {
			continue
		}
		value := int(budget.Int())
		switch value {
		case 0:
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		case -1:
			return ThinkingConfig{Mode: ModeAuto, Budget: -1}
		default:
			return ThinkingConfig{Mode: ModeBudget, Budget: value}
		}
	}

	return ThinkingConfig{}
}

func extractOpenAIConfig(body []byte) ThinkingConfig {
	return extractOpenAIConfigFromGetter(func(path string) ojson.Result {
		return ojson.GetBytesNoCopy(body, path)
	})
}

func extractOpenAIConfigFromGetter(get func(string) ojson.Result) ThinkingConfig {
	if effort := get("reasoning_effort"); effort.Exists() {
		value := effort.String()
		if value == "none" {
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		}
		return ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(value)}
	}
	return ThinkingConfig{}
}

func extractCodexConfig(body []byte) ThinkingConfig {
	return extractCodexConfigFromGetter(func(path string) ojson.Result {
		return ojson.GetBytesNoCopy(body, path)
	})
}

func extractCodexConfigFromGetter(get func(string) ojson.Result) ThinkingConfig {
	if effort := get("reasoning.effort"); effort.Exists() {
		value := effort.String()
		if value == "none" {
			return ThinkingConfig{Mode: ModeNone, Budget: 0}
		}
		return ThinkingConfig{Mode: ModeLevel, Level: ThinkingLevel(value)}
	}
	return ThinkingConfig{}
}

func extractCodexUsageConfig(body []byte) ThinkingConfig {
	if len(body) == 0 || !ojson.ValidBytes(body) {
		return ThinkingConfig{}
	}
	if config := extractConfigurationUpdateConfig(body); hasThinkingConfig(config) {
		return config
	}
	return extractCodexConfig(body)
}

func extractCodexUsageConfigDoc(doc *ojson.Doc, docValid bool) ThinkingConfig {
	if doc == nil || !docValid {
		return ThinkingConfig{}
	}
	if config := extractConfigurationUpdateConfigDoc(doc, docValid); hasThinkingConfig(config) {
		return config
	}
	return extractCodexConfigFromGetter(doc.Get)
}
