package management

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/udit19199/relay/internal/misc"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

const (
	claudeUsageURL     = "https://api.anthropic.com/api/oauth/usage"
	claudeQuotaTimeout = 8 * time.Second
)

type claudeUsageWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

func isClaudeAuth(auth *coreauth.Auth) bool {
	return auth != nil &&
		strings.EqualFold(strings.TrimSpace(auth.Provider), "claude") &&
		claudeAccessToken(auth) != ""
}

func claudeAccessToken(auth *coreauth.Auth) string {
	if auth == nil {
		return ""
	}
	if v := misc.MetadataString(auth.Metadata, "accessToken"); v != "" {
		return v
	}
	return misc.MetadataString(auth.Metadata, "access_token")
}

func claudeTokenExpired(auth *coreauth.Auth) bool {
	raw := misc.MetadataString(auth.Metadata, "expired")
	if raw == "" {
		return true
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if expiredAt, errParse := time.Parse(layout, raw); errParse == nil {
			return expiredAt.Before(time.Now())
		}
	}
	return true
}

func (h *Handler) fetchClaudeQuota(ctx context.Context, auth *coreauth.Auth) (QuotaFetchResponse, error) {
	body, status, errFetch := h.claudeUsageBody(ctx, auth, claudeAccessToken(auth))
	if errFetch != nil {
		return QuotaFetchResponse{}, errFetch
	}
	if status == http.StatusUnauthorized && claudeTokenExpired(auth) && claudeHasRefreshToken(auth) {
		refreshed := h.refreshClaudeAuth(ctx, auth)
		if refreshed == nil {
			return QuotaFetchResponse{}, fmt.Errorf("usage request returned status %d", status)
		}
		body, status, errFetch = h.claudeUsageBody(ctx, refreshed, claudeAccessToken(refreshed))
		if errFetch != nil {
			return QuotaFetchResponse{}, errFetch
		}
	}
	if status != http.StatusOK {
		return QuotaFetchResponse{}, fmt.Errorf("usage request returned status %d", status)
	}
	return parseClaudeUsage(body)
}

func (h *Handler) claudeUsageBody(ctx context.Context, auth *coreauth.Auth, token string) ([]byte, int, error) {
	if token == "" {
		return nil, 0, fmt.Errorf("claude credential has no access token")
	}
	return h.usageBody(ctx, auth, claudeUsageURL, token, claudeQuotaTimeout, map[string]string{"anthropic-beta": "oauth-2025-04-20"})
}

func (h *Handler) usageBody(ctx context.Context, auth *coreauth.Auth, url, token string, timeout time.Duration, headers map[string]string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, errReq := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if errReq != nil {
		return nil, 0, fmt.Errorf("build usage request: %w", errReq)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "relay")
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, errDo := (&http.Client{Transport: h.apiCallTransport(auth, "")}).Do(req)
	if errDo != nil {
		return nil, 0, fmt.Errorf("usage request failed: %w", errDo)
	}
	defer func() { _ = resp.Body.Close() }()
	body, errRead := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if errRead != nil {
		return nil, 0, fmt.Errorf("read usage response: %w", errRead)
	}
	return body, resp.StatusCode, nil
}

func (h *Handler) refreshClaudeAuth(ctx context.Context, auth *coreauth.Auth) *coreauth.Auth {
	if h == nil || h.authManager == nil {
		return nil
	}
	refreshed, errRefresh := h.authManager.ForceRefreshAuth(context.WithoutCancel(ctx), auth.ID)
	if errRefresh != nil {
		return nil
	}
	return refreshed
}

func claudeHasRefreshToken(auth *coreauth.Auth) bool {
	return misc.MetadataString(auth.Metadata, "refresh_token") != ""
}

func parseClaudeUsage(body []byte) (QuotaFetchResponse, error) {
	var decoded struct {
		FiveHour *claudeUsageWindow `json:"five_hour"`
		SevenDay *claudeUsageWindow `json:"seven_day"`
	}
	if errJSON := json.Unmarshal(body, &decoded); errJSON != nil {
		return QuotaFetchResponse{}, fmt.Errorf("usage response is not valid JSON")
	}
	if decoded.SevenDay == nil || decoded.SevenDay.Utilization == nil {
		return QuotaFetchResponse{}, fmt.Errorf("usage response has no weekly window")
	}
	group := QuotaGroup{DisplayName: "Claude"}
	for _, item := range []struct {
		name   string
		window *claudeUsageWindow
	}{
		{"5h", decoded.FiveHour},
		{"weekly", decoded.SevenDay},
	} {
		if item.window == nil || item.window.Utilization == nil {
			continue
		}
		remaining := min(1, max(0, 1-*item.window.Utilization/100))
		group.Buckets = append(group.Buckets, QuotaBucket{
			Window:            item.name,
			RemainingFraction: remaining,
			ResetTime:         item.window.ResetsAt,
		})
	}
	if len(group.Buckets) == 0 {
		return QuotaFetchResponse{}, fmt.Errorf("usage response has no windows")
	}
	return QuotaFetchResponse{Groups: []QuotaGroup{group}}, nil
}
