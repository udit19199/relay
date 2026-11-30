package util

import (
	"net/http"

	log "github.com/sirupsen/logrus"
	"github.com/udit19199/relay/internal/config"
	"github.com/udit19199/relay/internal/proxyutil"
)

func SetProxy(cfg *config.SDKConfig, httpClient *http.Client) *http.Client {
	if cfg == nil || httpClient == nil {
		return httpClient
	}

	transport, _, errBuild := proxyutil.BuildHTTPTransport(cfg.ProxyURL)
	if errBuild != nil {
		log.Errorf("%v", errBuild)
	}
	if transport != nil {
		httpClient.Transport = transport
	}
	return httpClient
}
