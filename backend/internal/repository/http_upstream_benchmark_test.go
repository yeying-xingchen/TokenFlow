package repository

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var httpClientSink *http.Client

// Include proxy normalization, cache key construction and locking on every hit.
func BenchmarkHTTPUpstreamProxyClient(b *testing.B) {
	cfg := &config.Config{Gateway: config.GatewayConfig{ResponseHeaderTimeout: 300}}
	const proxyURL = "http://127.0.0.1:8080"
	b.Run("新建", func(b *testing.B) {
		settings := defaultPoolSettings(cfg)
		b.ReportAllocs()
		for b.Loop() {
			_, proxy, err := normalizeProxyURL(proxyURL)
			if err != nil {
				b.Fatal(err)
			}
			transport, err := buildUpstreamTransport(settings, proxy, upstreamProtocolModeDefault)
			if err != nil {
				b.Fatal(err)
			}
			httpClientSink = &http.Client{Transport: transport}
		}
	})
	for _, tc := range []struct{ name, proxy string }{
		{"直连", ""},
		{"复用", proxyURL},
		{"SOCKS5", "socks5://user:pass@localhost:1080"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			svc := NewHTTPUpstream(cfg).(*httpUpstreamService)
			entry, err := svc.getOrCreateClient(tc.proxy, 12345, 16)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				got, err := svc.getOrCreateClient(tc.proxy, 12345, 16)
				if err != nil || got != entry {
					b.Fatalf("expected cache hit, err=%v", err)
				}
			}
		})
	}
}

// Measure the production acquire path under contention, excluding network I/O.
func BenchmarkHTTPUpstreamParallelAcquire(b *testing.B) {
	cfg := &config.Config{Gateway: config.GatewayConfig{OpenAIHTTP2: config.GatewayOpenAIHTTP2Config{
		Enabled: true, AllowProxyFallbackToHTTP1: true,
	}}}
	svc := NewHTTPUpstream(cfg).(*httpUpstreamService)
	const proxy = "http://user:pass@proxy.example:8080"
	entry, err := svc.getClientEntry(proxy, 12345, 16, service.HTTPUpstreamProfileOpenAI, false, true)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			got, err := svc.acquireClientWithProfile(proxy, 12345, 16, service.HTTPUpstreamProfileOpenAI)
			if err != nil || got != entry {
				b.Errorf("expected cache hit, err=%v", err)
				return
			}
			atomic.AddInt64(&got.inFlight, -1)
		}
	})
}
