package helps

import (
	"github.com/udit19199/relay/internal/config"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func poolEnabled() *coreauth.ProxyConnectionPoolOverride {
	enabled := true
	return &coreauth.ProxyConnectionPoolOverride{Enabled: &enabled}
}

func poolOptInAuth(id string) *coreauth.Auth {
	return &coreauth.Auth{ID: id, ProxyConnectionPool: poolEnabled()}
}

func poolAuth(id string, override *coreauth.ProxyConnectionPoolOverride) *coreauth.Auth {
	return &coreauth.Auth{ID: id, ProxyConnectionPool: override}
}

func poolBlock() *coreauth.ProxyConnectionPoolOverride {
	return &coreauth.ProxyConnectionPoolOverride{}
}

func testConfig() *config.Config { return &config.Config{} }
