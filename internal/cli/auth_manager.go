package cli

import (
	authlogin "github.com/udit19199/relay/internal/auth/login"
)

func newAuthManager() *authlogin.Manager {
	store := authlogin.GetTokenStore()
	manager := authlogin.NewManager(store,
		authlogin.NewCodexAuthenticator(),
		authlogin.NewClaudeAuthenticator(),
		authlogin.NewXAIAuthenticator(),
		authlogin.NewDevinAuthenticator(),
	)
	return manager
}
