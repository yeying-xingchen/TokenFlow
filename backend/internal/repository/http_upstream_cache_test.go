package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestHTTPUpstreamProxyCacheIdentity(t *testing.T) {
	s := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
		ConnectionPoolIsolation: config.ConnectionPoolIsolationProxy,
	}}).(*httpUpstreamService)
	first := mustGetOrCreateClient(t, s, " http://user:p%40ss@PROXY.local:80/ignored ", 1, 3)
	const proxy = "http://user:p%40ss@proxy.local"
	require.Same(t, first, mustGetOrCreateClient(t, s, proxy, 2, 8))
	require.NotSame(t, first, mustGetOrCreateClient(t, s, "http://user:new@proxy.local", 1, 3))
	_, err := s.acquireClient("://invalid", 1, 3)
	require.Error(t, err)
	require.Len(t, s.clients, 2)

	socks := mustGetOrCreateClient(t, s, "socks5://proxy.local:1080", 1, 3)
	require.Same(t, socks, mustGetOrCreateClient(t, s, "socks5h://proxy.local:1080", 2, 8))
	key, parsed, err := s.normalizedProxy("http://[2001:db8::1]:80")
	require.NoError(t, err)
	require.Equal(t, "http://[2001:db8::1]", key)
	require.Empty(t, parsed.Port())
	require.Equal(t, "2001:db8::1", parsed.Hostname())
}

func TestHTTPUpstreamWarmProxyRechecksFallback(t *testing.T) {
	s := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
		OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{Enabled: true, AllowProxyFallbackToHTTP1: true, FallbackErrorThreshold: 1},
	}}).(*httpUpstreamService)
	const proxy = "http://proxy.local:8080"
	acquire := func() *upstreamClientEntry {
		entry, err := s.acquireClientWithProfile(proxy, 7, 1, service.HTTPUpstreamProfileOpenAI)
		require.NoError(t, err)
		entry.release()
		return entry
	}
	h2 := acquire()
	require.Equal(t, upstreamProtocolModeOpenAIH2, h2.protocolMode)
	s.recordOpenAIHTTP2Failure(service.HTTPUpstreamProfileOpenAI, h2.protocolMode, h2.proxyKey, errors.New("http2: protocol error"))
	require.Equal(t, upstreamProtocolModeOpenAIH1Fallback, acquire().protocolMode)
	state := s.getOrCreateOpenAIHTTP2FallbackState(proxy)
	state.mu.Lock()
	state.fallbackUntil = time.Now().Add(-time.Second)
	state.mu.Unlock()
	require.Same(t, h2, acquire())
}

func TestHTTPUpstreamConcurrentAcquireAndEviction(t *testing.T) {
	s := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{MaxUpstreamClients: 2}}).(*httpUpstreamService)
	const proxy = "http://proxy.local:8888"
	const workers = 32
	var wg sync.WaitGroup
	entries := make([]*upstreamClientEntry, workers)
	errs := make([]error, workers)
	start := make(chan struct{})
	for i := range workers {
		wg.Go(func() {
			<-start
			if i%2 == 0 {
				entries[i], errs[i] = s.acquireClient(proxy, 7, 4)
			} else {
				entries[i], errs[i] = s.acquireClientWithTLS(proxy, 7, 4, &tlsfingerprint.Profile{Name: "test"}, service.HTTPUpstreamProfileDefault)
			}
		})
	}
	close(start)
	wg.Wait()
	for i, entry := range entries {
		require.NoError(t, errs[i])
		require.Same(t, entries[i%2], entry)
	}
	require.NotSame(t, entries[0], entries[1])
	require.Len(t, s.clients, 2)
	for _, entry := range entries[:2] {
		require.EqualValues(t, workers/2, atomic.LoadInt64(&entry.inFlight))
	}
	_, err := s.acquireClient(proxy, 8, 4)
	require.ErrorIs(t, err, errUpstreamClientLimitReached)
	for i, entry := range entries {
		if i%2 == 0 {
			wg.Go(entry.release)
		}
	}
	wg.Wait()
	third, err := s.acquireClient(proxy, 8, 4)
	require.NoError(t, err)
	require.False(t, hasEntry(s, entries[0]))
	require.True(t, hasEntry(s, entries[1]))
	third.release()
	for i := 1; i < workers; i += 2 {
		entries[i].release()
	}
	requireNoUpstreamInFlight(t, s)
}

func TestHTTPUpstreamProxyCacheConcurrentReplacement(t *testing.T) {
	s := NewHTTPUpstream(nil).(*httpUpstreamService)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range len(s.proxies) {
				raw := fmt.Sprintf("http://user%d:pass%d@proxy.local:8080", i, j)
				key, u, err := s.normalizedProxy(raw)
				if err != nil || key != raw || u.String() != raw {
					t.Errorf("incorrect proxy after slot replacement: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestHTTPUpstreamFingerprintProxyRedirectRouting(t *testing.T) {
	_, proxy, err := normalizeProxyURL("http://proxy.local:8888")
	require.NoError(t, err)
	tr, err := buildUpstreamTransportWithTLSFingerprint(defaultPoolSettings(nil), proxy, &tlsfingerprint.Profile{})
	require.NoError(t, err)
	require.NotNil(t, tr.DialTLSContext)
	require.NotNil(t, tr.DialContext)
	require.NotNil(t, tr.Proxy)
	got, err := tr.Proxy(&http.Request{URL: &url.URL{Scheme: "https"}})
	require.NoError(t, err)
	require.Nil(t, got, "the custom TLS dialer already tunnels through the proxy")
	got, err = tr.Proxy(&http.Request{URL: &url.URL{Scheme: "http"}})
	require.NoError(t, err)
	require.Equal(t, proxy, got, "plain HTTP redirects must use the same proxy")
}

func TestHTTPUpstreamDialBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dial := withUpstreamDialTimeout(func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}, defaultUpstreamDialTimeout)
		for _, limit := range []time.Duration{time.Second, time.Minute} {
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			start := time.Now()
			_, err := dial(ctx, "tcp", "upstream.example:443")
			cancel()
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Equal(t, min(limit, defaultUpstreamDialTimeout), time.Since(start))
		}
	})
}
