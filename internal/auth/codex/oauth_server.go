package codex

import "github.com/udit19199/relay/internal/auth/oauthcallback"

type OAuthServer = oauthcallback.Server

type OAuthResult = oauthcallback.Result

func NewOAuthServer(port int) *OAuthServer {
	return oauthcallback.New(port, oauthcallback.Config{
		CallbackPath:       "/auth/callback",
		DefaultPlatformURL: "https://platform.openai.com",
		SuccessHTML:        LoginSuccessHtml,
		SetupNoticeHTML:    SetupNoticeHtml,
	})
}
