package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAISSEDeltaMetadataAndFlush(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const preamble = "event: response.created\n" + `data: {"type":"response.created","response":{"id":"resp_sse","created_at":123}}` + "\n\n" +
		"event: response.output_text.delta\n" + `data:{"delta":""}` + "\n\n"
	const first = "event: response.in_progress\n" + `data: {"type":"response.output_text.delta","delta":"hello"}` + "\n\n"
	const second = "event: response.output_text.delta\n" + `data:{"delta":"!","data":[{"url":"https://example.org/image"}],"usage":{"input_tokens":5,"output_tokens":2}}` + "\n\n"
	const terminal = `data: [DONE]` + "\n\n"
	const stream = preamble + first + second + terminal
	for _, path := range []string{"native", "passthrough"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			w := &passthroughFlushTestWriter{ResponseWriter: c.Writer, recorder: rec, failAfterWrites: -1}
			c.Writer = w
			s := &OpenAIGatewayService{cfg: &config.Config{}}
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(stream))}
			account := &Account{ID: 1, Platform: PlatformOpenAI}
			var usage *OpenAIUsage
			if path == "native" {
				r, err := s.handleStreamingResponse(context.Background(), resp, c, account, time.Now(), "alias", "mapped")
				require.NoError(t, err)
				require.Equal(t, 1, r.imageCount)
				usage = r.usage
			} else {
				r, err := s.handleStreamingResponsePassthrough(context.Background(), resp, c, account, time.Now(), "alias", "mapped")
				require.NoError(t, err)
				require.Equal(t, 1, r.imageCount)
				usage = r.usage
			}
			require.Equal(t, 5, usage.InputTokens)
			require.Equal(t, 2, usage.OutputTokens)
			require.Equal(t, stream, rec.Body.String())
			require.Equal(t, []int{len(preamble + first), len(preamble + first + second), len(stream)}, w.flushBodyLengths)
		})
	}
}

// Measure the handler up to the first downstream flush separately from total
// stream cost. The in-memory upstream and sink intentionally exclude network IO.
type openAISSEBenchmarkWriter struct {
	header     http.Header
	start      time.Time
	firstFlush time.Duration
}

func (w *openAISSEBenchmarkWriter) Header() http.Header       { return w.header }
func (*openAISSEBenchmarkWriter) WriteHeader(int)             {}
func (*openAISSEBenchmarkWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *openAISSEBenchmarkWriter) Flush() {
	if w.firstFlush == 0 {
		w.firstFlush = time.Since(w.start)
	}
}

// Each operation replays a complete stream. Report delta frames/s separately
// from streams/s: the number of model tokens in a delta is not fixed.
func BenchmarkOpenAISSEForwardParallel(b *testing.B) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	const deltas = 128
	const delta = `data: {"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"hello"}` + "\n\n"
	stream := `data: {"type":"response.created","response":{"id":"resp_1","model":"gpt-5","created_at":123}}` + "\n\n" +
		strings.Repeat(delta, deltas) + `data: {"type":"response.completed","response":{"id":"resp_1","created_at":123,"usage":{"input_tokens":5,"output_tokens":128}}}` + "\n\n"
	cfg := &config.Config{Gateway: config.GatewayConfig{StreamDataIntervalTimeout: 30, StreamKeepaliveInterval: 15}}
	svc := &OpenAIGatewayService{cfg: cfg, toolCorrector: NewCodexToolCorrector()}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		account := &Account{ID: 1, Platform: PlatformOpenAI}
		for pb.Next() {
			w := &openAISSEBenchmarkWriter{header: http.Header{}, start: time.Now()}
			c := gin.CreateTestContextOnly(w, engine)
			c.Request = req
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(stream))}
			result, err := svc.handleStreamingResponse(context.Background(), resp, c, account, w.start, "gpt-5", "gpt-5")
			if err != nil || w.firstFlush == 0 || result == nil || result.usage.OutputTokens != deltas {
				b.Errorf("invalid stream result: %v", err)
				return
			}
		}
	})
	b.StopTimer()
	rate := float64(b.N) / b.Elapsed().Seconds()
	b.ReportMetric(rate, "streams/s")
	b.ReportMetric(rate*deltas, "deltas/s")
}

func BenchmarkOpenAISSEForward(b *testing.B) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	const preamble = "event: response.created\n" + `data: {"type":"response.created","response":{"id":"resp_1","model":"gpt-5","created_at":123}}` + "\n\n" +
		"event: response.in_progress\n" + `data: {"type":"response.in_progress","response":{"id":"resp_1","created_at":123}}` + "\n\n" +
		"event: response.output_item.added\n" + `data: {"type":"response.output_item.added","item":{"id":"msg_1","type":"message","content":[]}}` + "\n\n" +
		"event: response.content_part.added\n" + `data: {"type":"response.content_part.added","part":{"type":"output_text","text":""}}` + "\n\n"
	const delta = "event: response.output_text.delta\n" + `data: {"type":"response.output_text.delta","sequence_number":5,"item_id":"msg_1","output_index":0,"content_index":0,"delta":"hello"}` + "\n\n"
	const terminal = "event: response.completed\n" + `data: {"type":"response.completed","response":{"id":"resp_1","created_at":123,"output":[{"type":"message","content":[{"type":"output_text","text":"hello"}]}],"usage":{"input_tokens":5,"output_tokens":2}}}` + "\n\n"
	for _, path := range []string{"native", "passthrough"} {
		for _, n := range []int{1, 128} {
			stream := preamble + strings.Repeat(delta, n) + terminal
			name := "one-delta"
			if n > 1 {
				name = "128-deltas"
			}
			b.Run(path+"/"+name, func(b *testing.B) {
				s := &OpenAIGatewayService{cfg: &config.Config{}}
				account := &Account{ID: 1, Platform: PlatformOpenAI}
				req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				var firstFlush time.Duration
				b.ReportAllocs()
				b.SetBytes(int64(len(stream)))
				for b.Loop() {
					w := &openAISSEBenchmarkWriter{header: http.Header{}}
					c := gin.CreateTestContextOnly(w, engine)
					c.Request = req
					resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(stream))}
					var err error
					w.start = time.Now()
					if path == "native" {
						_, err = s.handleStreamingResponse(context.Background(), resp, c, account, w.start, "gpt-5", "gpt-5")
					} else {
						_, err = s.handleStreamingResponsePassthrough(context.Background(), resp, c, account, w.start, "gpt-5", "gpt-5")
					}
					if err != nil || w.firstFlush == 0 {
						b.Fatalf("stream error: %v, first flush: %v", err, w.firstFlush)
					}
					firstFlush += w.firstFlush
				}
				b.ReportMetric(float64(firstFlush.Nanoseconds())/float64(b.N), "ns/first-flush")
			})
		}
	}
}
