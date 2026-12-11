package management

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/udit19199/relay/internal/misc"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

const (
	codexUsageURL     = "https://chatgpt.com/backend-api/wham/usage"
	codexQuotaTimeout = 8 * time.Second
)

type codexUsageWindow struct {
	UsedPercent *float64 `json:"used_percent"`
	ResetAt     int64    `json:"reset_at"`
}

func isCodexAuth(auth *coreauth.Auth) bool {
	return auth != nil &&
		strings.EqualFold(strings.TrimSpace(auth.Provider), "codex") &&
		misc.MetadataString(auth.Metadata, "access_token") != ""
}

func (h *Handler) fetchCodexQuota(ctx context.Context, auth *coreauth.Auth) (QuotaFetchResponse, error) {
	headers := map[string]string{"Originator": "codex_cli_rs"}
	if accountID := misc.MetadataString(auth.Metadata, "account_id"); accountID != "" {
		headers["ChatGPT-Account-Id"] = accountID
	}
	body, status, errFetch := h.usageBody(ctx, auth, codexUsageURL, misc.MetadataString(auth.Metadata, "access_token"), codexQuotaTimeout, headers)
	if errFetch != nil {
		return QuotaFetchResponse{}, errFetch
	}
	if status != http.StatusOK {
		return QuotaFetchResponse{}, fmt.Errorf("usage request returned status %d", status)
	}
	return parseCodexUsage(body)
}

func parseCodexUsage(body []byte) (QuotaFetchResponse, error) {
	var decoded struct {
		RateLimit *struct {
			Primary   *codexUsageWindow `json:"primary_window"`
			Secondary *codexUsageWindow `json:"secondary_window"`
		} `json:"rate_limit"`
	}
	if errJSON := json.Unmarshal(body, &decoded); errJSON != nil {
		return QuotaFetchResponse{}, fmt.Errorf("usage response is not valid JSON")
	}
	if decoded.RateLimit == nil || decoded.RateLimit.Secondary == nil || decoded.RateLimit.Secondary.UsedPercent == nil {
		return QuotaFetchResponse{}, fmt.Errorf("usage response has no weekly window")
	}
	group := QuotaGroup{DisplayName: "Codex"}
	for _, item := range []struct {
		name   string
		window *codexUsageWindow
	}{
		{"5h", decoded.RateLimit.Primary},
		{"weekly", decoded.RateLimit.Secondary},
	} {
		if item.window == nil || item.window.UsedPercent == nil {
			continue
		}
		bucket := QuotaBucket{
			Window:            item.name,
			RemainingFraction: min(1, max(0, 1-*item.window.UsedPercent/100)),
		}
		if item.window.ResetAt > 0 {
			bucket.ResetTime = time.Unix(item.window.ResetAt, 0).UTC().Format(time.RFC3339)
		}
		group.Buckets = append(group.Buckets, bucket)
	}
	return QuotaFetchResponse{Groups: []QuotaGroup{group}}, nil
}
