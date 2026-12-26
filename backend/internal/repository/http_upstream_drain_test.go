package repository

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/stretchr/testify/require"
)

func TestHTTPUpstreamSSEAvoidsBufferedGzip(t *testing.T) {
	const first = "data: first\n\n"
	finish := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Received-Encoding", r.Header.Get("Accept-Encoding"))
		var dst io.Writer = w
		if r.Header.Get("Accept-Encoding") == "gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			defer zw.Close()
			dst = zw // This relay flushes HTTP, but not its gzip stream.
		}
		_, _ = io.WriteString(dst, first)
		_ = http.NewResponseController(w).Flush()
		select {
		case <-finish:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(finish)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := doUpstreamRequest(srv.Client(), req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, "identity", resp.Header.Get("X-Received-Encoding"))
	require.Empty(t, req.Header.Get("Accept-Encoding"))
	buf := make([]byte, len(first))
	_, err = io.ReadFull(resp.Body, buf)
	require.NoError(t, err)
	require.Equal(t, first, string(buf))
}

func TestHTTPUpstreamPreservesEncodingOutsideAutomaticSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Received-Encoding", r.Header.Get("Accept-Encoding"))
	}))
	defer srv.Close()
	for _, tc := range []struct{ accept, encoding, want string }{
		{"application/json", "", "gzip"}, {"text/event-stream", "gzip", "gzip"}, {"text/event-stream", "br", "br"},
	} {
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Accept", tc.accept)
		if tc.encoding != "" {
			req.Header.Set("Accept-Encoding", tc.encoding)
		}
		resp, err := doUpstreamRequest(srv.Client(), req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, tc.want, resp.Header.Get("X-Received-Encoding"))
	}
}

func TestHTTPUpstreamDrainContinuousPingsCannotExtendBudget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_ = http.NewResponseController(w).Flush()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				_, _ = io.WriteString(w, ": ping\n\n")
				_ = http.NewResponseController(w).Flush()
			}
		}
	}))
	defer srv.Close()
	client, cancelClient := context.WithCancel(context.Background())
	defer cancelClient()
	req, err := http.NewRequestWithContext(pkghttputil.DetachUpstreamContext(client), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err := doUpstreamRequest(srv.Client(), req, 40*time.Millisecond)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	cancelClient()
	started := time.Now()
	body, err := io.ReadAll(resp.Body)
	require.Error(t, err)
	require.Contains(t, string(body), ": ping")
	require.Less(t, time.Since(started), time.Second)
}

func TestHTTPUpstreamDrainPreservesLateTerminalUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_ = http.NewResponseController(w).Flush()
		time.Sleep(20 * time.Millisecond)
		_, _ = io.WriteString(w, "data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":7}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()
	client, cancelClient := context.WithCancel(context.Background())
	defer cancelClient()
	req, err := http.NewRequestWithContext(pkghttputil.DetachUpstreamContext(client), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err := doUpstreamRequest(srv.Client(), req, 200*time.Millisecond)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	cancelClient()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.True(t, strings.Contains(string(body), "output_tokens\":7") && strings.Contains(string(body), "message_stop"))
}
