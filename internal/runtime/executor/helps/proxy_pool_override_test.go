package helps

import (
	"context"
	"net/http"
	"testing"
	"time"

	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func boolPtr(v bool) *bool { return &v }

func TestProxyPoolRequiresCredentialOptIn(t *testing.T) {
	ResetProxyTransports()
	t.Cleanup(ResetProxyTransports)

	cfg := testConfig()
	optedIn := poolOptInAuth("ollama-key")
	plain := &coreauth.Auth{ID: "other-key"}

	pooled := pooledProxyTransport("direct", cfg, optedIn)
	if pooled == nil {
		t.Fatal("opted-in credential got no transport")
	}
	if pooled.IdleConnTimeout != proxyPoolDefaultIdleConnTimeout {
		t.Fatalf("IdleConnTimeout = %s, want default %s", pooled.IdleConnTimeout, proxyPoolDefaultIdleConnTimeout)
	}
	if pooledProxyTransport("direct", cfg, optedIn) != pooled {
		t.Fatal("opted-in credential does not reuse its pool")
	}
	if pooledProxyTransport("direct", cfg, plain) == pooled {
		t.Fatal("credential without the block shared the pool")
	}
	first := pooledProxyTransport("direct", cfg, plain)
	second := pooledProxyTransport("direct", cfg, plain)
	if first == second {
		t.Fatal("credential without the block must not be pooled")
	}
	if tr := pooledProxyTransport("direct", nil, optedIn); tr == nil || tr != pooled {
		t.Fatal("nil config must still honour the credential block")
	}
}

func TestProxyPoolExplicitDisable(t *testing.T) {
	ResetProxyTransports()
	t.Cleanup(ResetProxyTransports)

	optedOut := poolAuth("no-pool", &coreauth.ProxyConnectionPoolOverride{Enabled: boolPtr(false)})
	first := pooledProxyTransport("direct", testConfig(), optedOut)
	second := pooledProxyTransport("direct", testConfig(), optedOut)
	if first == nil || second == nil {
		t.Fatal("transport missing")
	}
	if first == second {
		t.Fatal("credential that disabled pooling was still pooled")
	}
	if proxyTransportCache.Len() != 0 {
		t.Fatalf("opted-out credential polluted the cache: %d entries", proxyTransportCache.Len())
	}
}

func TestProxyPoolPartialSettings(t *testing.T) {
	ResetProxyTransports()
	t.Cleanup(ResetProxyTransports)

	partial := poolAuth("partial", &coreauth.ProxyConnectionPoolOverride{IdleConnTimeout: "45s"})
	tr := pooledProxyTransport("direct", testConfig(), partial)
	if tr == nil {
		t.Fatal("pooled transport missing")
	}
	if tr.IdleConnTimeout != 45*time.Second {
		t.Fatalf("IdleConnTimeout = %s, want 45s from the block", tr.IdleConnTimeout)
	}
	if tr.MaxIdleConnsPerHost != proxyPoolDefaultMaxIdleConnsPerHost {
		t.Fatalf("MaxIdleConnsPerHost = %d, want the default %d", tr.MaxIdleConnsPerHost, proxyPoolDefaultMaxIdleConnsPerHost)
	}

	other := poolAuth("partial-2", &coreauth.ProxyConnectionPoolOverride{IdleConnTimeout: "60s"})
	if pooledProxyTransport("direct", testConfig(), other) == tr {
		t.Fatal("different settings shared one pool")
	}
}

func TestProxyPoolCredentialOptInWithoutProxyURL(t *testing.T) {
	ResetProxyTransports()
	t.Cleanup(ResetProxyTransports)

	cfg := testConfig()
	auth := poolOptInAuth("no-proxy-url")
	pooled := pooledProxyTransport("", cfg, auth)
	if pooled == nil {
		t.Fatal("opted-in credential without proxy-url got no transport")
	}
	if pooled.Proxy == nil {
		t.Fatal("inherited environment proxy behavior must be preserved")
	}
	if pooledProxyTransport("", cfg, auth) != pooled {
		t.Fatal("inherited pool not reused")
	}
	if tr := pooledProxyTransport("", cfg, &coreauth.Auth{ID: "plain"}); tr != nil {
		t.Fatal("unopted credential must keep using http.DefaultTransport")
	}
	client := NewProxyAwareHTTPClient(context.Background(), cfg, auth, 0)
	if client.Transport != pooled {
		t.Fatalf("client transport = %T, want the pooled transport", client.Transport)
	}
	injected := roundTripperFunc(func(*http.Request) (*http.Response, error) { return nil, nil })
	ctxWithRT := context.WithValue(context.Background(), "cliproxy.roundtripper", injected)
	injectedClient := NewProxyAwareHTTPClient(ctxWithRT, cfg, auth, 0)
	if injectedClient.Transport == pooled {
		t.Fatal("context RoundTripper must take priority when proxy-url is empty")
	}
	for _, raw := range []string{"0s", "-1s"} {
		zeroIdle := poolAuth("zero-no-proxy", &coreauth.ProxyConnectionPoolOverride{IdleConnTimeout: raw})
		if got := pooledProxyTransport("", cfg, zeroIdle); got == nil || !got.DisableKeepAlives {
			t.Fatalf("empty proxy-url with idle %s must disable keep-alives, got %+v", raw, got)
		}
	}
	for _, max := range []int{0, -1} {
		val := max
		zeroMax := poolAuth("max-no-proxy", &coreauth.ProxyConnectionPoolOverride{MaxIdleConnsPerHost: &val})
		if got := pooledProxyTransport("", cfg, zeroMax); got == nil || !got.DisableKeepAlives {
			t.Fatalf("empty proxy-url with max %d must disable keep-alives, got %+v", max, got)
		}
	}
}
