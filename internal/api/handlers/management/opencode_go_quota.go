package management

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/udit19199/relay/internal/misc"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

const (
	openCodeGoProvider     = "opencode-go"
	openCodeGoUsageURL     = "https://opencode.ai/inference/go/v1/usage"
	openCodeGoQuotaTimeout = 20 * time.Second
)

var errOpenCodeGoKeyRejected = errors.New("OpenCode Go rejected this key")

func isOpenCodeGoAuth(auth *coreauth.Auth) bool {
	return auth != nil && strings.EqualFold(strings.TrimSpace(auth.Provider), openCodeGoProvider)
}

func openCodeGoAPIKey(auth *coreauth.Auth) string {
	if key := misc.MetadataString(auth.Metadata, "api_key"); key != "" {
		return key
	}
	return tokenValueForAuth(auth)
}

func (h *Handler) fetchOpenCodeGoQuota(ctx context.Context, auth *coreauth.Auth) (QuotaFetchResponse, error) {
	key := openCodeGoAPIKey(auth)
	if key == "" {
		return QuotaFetchResponse{}, fmt.Errorf("opencode-go credential has no api_key")
	}
	body, status, errFetch := h.usageBody(ctx, auth, openCodeGoUsageURL, key, openCodeGoQuotaTimeout, nil)
	if errFetch != nil {
		return QuotaFetchResponse{}, errFetch
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return QuotaFetchResponse{}, errOpenCodeGoKeyRejected
	}
	if status != http.StatusOK {
		return QuotaFetchResponse{}, fmt.Errorf("usage request returned status %d", status)
	}
	return parseOpenCodeGoUsage(body)
}

func parseOpenCodeGoUsage(body []byte) (QuotaFetchResponse, error) {
	var decoded struct {
		Usage map[string]struct {
			Status   string   `json:"status"`
			Percent  *float64 `json:"percent"`
			ResetsAt string   `json:"resetsAt"`
		} `json:"usage"`
	}
	if errJSON := json.Unmarshal(body, &decoded); errJSON != nil {
		return QuotaFetchResponse{}, fmt.Errorf("usage response is not valid JSON")
	}
	group := QuotaGroup{DisplayName: "OpenCode Go"}
	for _, name := range []string{"rolling", "weekly", "monthly"} {
		window, ok := decoded.Usage[name]
		if !ok {
			continue
		}
		remaining := 0.0
		if window.Status != "rate-limited" {
			if window.Percent == nil {
				return QuotaFetchResponse{}, fmt.Errorf("usage window %s has no percent", name)
			}
			remaining = min(1, max(0, 1-*window.Percent/100))
		}
		group.Buckets = append(group.Buckets, QuotaBucket{
			Window:            name,
			RemainingFraction: remaining,
			ResetTime:         window.ResetsAt,
		})
	}
	if len(group.Buckets) == 0 {
		return QuotaFetchResponse{}, fmt.Errorf("usage response has no windows")
	}
	return QuotaFetchResponse{Groups: []QuotaGroup{group}}, nil
}
