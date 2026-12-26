package service

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAISSEBufferedSeparatorPreservesDocumentScanner(t *testing.T) {
	const stream = "event: response.output_text.delta\r\ndata: {\"delta\":\"hi\"}\r\n\r\n" +
		"event: keepalive\ndata:\n\nid: 1\ndata: {\"type\":\"keepalive\"}\n\n" +
		"data: {\"type\":\"a\"}{\"type\":\"b\"}\n\n" +
		"data: one\ndata: two\n\n: comment\n\ndata: [DONE]"
	scan := func(r io.Reader, pair bool) ([]string, int) {
		scanner := bufio.NewScanner(r)
		docs := newOpenAISSEJSONDocumentScanner(scanner)
		split := newBoundedSSESplit(nil, 2048, nil)
		if pair {
			split = docs.trackBufferedBoundary(split)
		}
		scanner.Split(split)
		var lines []string
		pairs := 0
		for docs.Scan() {
			lines = append(lines, docs.Text())
			if pair && docs.takeBufferedBoundary() {
				require.Empty(t, docs.Text())
				pairs++
				lines = append(lines, "")
			}
		}
		require.NoError(t, docs.Err())
		return lines, pairs
	}
	want, _ := scan(strings.NewReader(stream), false)
	got, n := scan(strings.NewReader(stream), true)
	require.Equal(t, want, got)
	require.Equal(t, 3, n)
	fragmented, n := scan(iotest.OneByteReader(strings.NewReader(stream)), true)
	require.Equal(t, want, fragmented)
	require.Zero(t, n, "never wait for a separator from the next upstream read")
}

func TestSSEReadPumpPairedDeltaDoesNotWaitForNextRead(t *testing.T) {
	const first = "event: response.output_text.delta\r\ndata: {\"delta\":\"first\"}\r\n\r\n"
	for _, fragmented := range []bool{false, true} {
		r, w := io.Pipe()
		var source io.ReadCloser = r
		if fragmented {
			source = struct {
				io.Reader
				io.Closer
			}{iotest.OneByteReader(r), r}
		}
		pump := newOpenAISSEReadPump(source, 1024)
		defer pump.Close()
		defer w.Close()
		go func() { _, _ = io.WriteString(w, first) }()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		for _, want := range []string{"event: response.output_text.delta", `data: {"delta":"first"}`, ""} {
			require.True(t, pump.Next(ctx, 0, nil, nil), "a complete event cannot wait for another write")
			require.Equal(t, want, pump.Text())
		}
		require.NoError(t, w.Close())
		require.False(t, pump.Next(ctx, 0, nil, nil))
		require.NoError(t, pump.Err())
	}
}

func TestPlainResponsesDeltaMatchesDecoder(t *testing.T) {
	for _, data := range []string{
		`{"type":"response.output_text.delta","sequence_number":4,"delta":"你好\n\"!","output_index":2,"content_index":3,"logprobs":[],"obfuscation":"abc"}`,
		`{"delta":" ","type":"response.reasoning_summary_text.delta","summary_index":3,"item_id":"rs_1"}`,
		`{"output_index":1,"item_id":"fc_1","type":"response.function_call_arguments.delta","delta":"{\"a\":1}"}`,
	} {
		var want apicompat.ResponsesStreamEvent
		require.NoError(t, json.Unmarshal([]byte(data), &want))
		got, ok := apicompat.ParsePlainResponsesDelta(data)
		require.True(t, ok, data)
		require.Equal(t, want, got)
	}
	for _, data := range []string{
		`{"type":"response.output_text.delta","delta":""}`,
		`{"type":"response.output_text.delta","delta":"first","delta":"second"}`,
		`{"type":"response.output_text.delta","delta":"hi","sequence_number":1,"sequence_number":2}`,
		`{"type":"response.output_text.delta","delta":"hi","sequence_\u006eumber":1}`,
		`{"type":"response.output_text.delta","delta":"hi","type":"response.failed"}`,
		`{"type":"response.output_text.delta","delta":"hi","us\u0061ge":{"output_tokens":3}}`,
		`{"type":"response.output_text.delta","delta":"hi","response":{"model":"gpt-5.5"}}`,
		`{"type":"response.output_text.delta","delta":"hi","data":[{"url":"img"}]}`,
		`{"type":"response.output_text.delta","delta":{},"output_index":"1"}`,
		`{"type":"response.output_text.delta","delta":"hi"} trailing`,
		`{"type":"response.output_text.delta","delta":"\ud83d\ude00"}`,
		`{"delta":"hi"}`, `data: [DONE]`,
	} {
		_, ok := apicompat.ParsePlainResponsesDelta(data)
		require.False(t, ok, data)
	}
}

func TestOpenAIPlainDeltasReconstructTerminalOutput(t *testing.T) {
	const stream = `data: {"type":"response.reasoning_summary_text.delta","delta":"think"}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"你好\n"}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"world","usage":{"input_tokens":4}}` + "\n\n" +
		`data: {"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","name":"lookup","call_id":"call_1"}}` + "\n\n" +
		`data: {"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"q\":1}"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"id":"resp_1","output":[]}}` + "\n\n"
	w := newOpenAIResponseFlushRecorder()
	result, err := runOpenAIResponseFlushTest(w, io.NopCloser(strings.NewReader(stream)), config.GatewayConfig{StreamDataIntervalTimeout: 10})
	require.NoError(t, err)
	require.Equal(t, 4, result.usage.InputTokens)
	body, _ := w.snapshot()
	terminal := body[strings.LastIndex(body, "data: ")+len("data: "):]
	var event apicompat.ResponsesStreamEvent
	require.NoError(t, json.Unmarshal([]byte(terminal), &event))
	require.NotNil(t, event.Response)
	require.Len(t, event.Response.Output, 3)
	require.Equal(t, "think", event.Response.Output[0].Summary[0].Text)
	require.Equal(t, "你好\nworld", event.Response.Output[1].Content[0].Text)
	require.Equal(t, `{"q":1}`, event.Response.Output[2].Arguments)
}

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

// Include request transforms in TTFT, but not network latency, the model's
// generation time, or a test recorder copying the whole upstream request.
type openAITTFTBenchmarkUpstream struct{ httpUpstreamRecorder }

func (*openAITTFTBenchmarkUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	_ = req.Body.Close()
	const stream = `data: {"type":"response.created","response":{"id":"resp_1","model":"gpt-5.5","created_at":123}}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"hello"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"id":"resp_1","created_at":123,"usage":{"input_tokens":5,"output_tokens":1}}}` + "\n\n"
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
}

func BenchmarkOpenAIResponsesForwardTTFT(b *testing.B) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	const message = `,{"type":"message","role":"assistant","content":[{"type":"output_text","text":"`
	body := []byte(`{"model":"gpt-5.5","input":[{"role":"user","content":"ask"}` +
		strings.Repeat(message+strings.Repeat(`some text here\n`, 1024)+`"}]}`, 32) +
		`,{"role":"user","content":"next"}],"instructions":"answer briefly","tools":[{"type":"function","name":"lookup"}],"store":false,"stream":true}`)
	for _, tc := range []struct {
		name, kind  string
		passthrough bool
	}{
		{"native", AccountTypeAPIKey, false},
		{"passthrough", AccountTypeAPIKey, true},
		{"oauth", AccountTypeOAuth, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: &openAITTFTBenchmarkUpstream{}}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: tc.kind, Status: StatusActive,
				Credentials: map[string]any{"api_key": "sk-test", "access_token": "test"},
				Extra:       map[string]any{"openai_responses_supported": true, "openai_passthrough": tc.passthrough}}
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			req.Header.Set("Content-Type", "application/json")
			var firstFlush time.Duration
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				w := &openAISSEBenchmarkWriter{header: http.Header{}}
				c := gin.CreateTestContextOnly(w, engine)
				c.Request = req
				MarkOpenAIRequestBodyJSONValidated(c)
				w.start = time.Now()
				result, err := svc.Forward(req.Context(), c, account, body)
				if err != nil || w.firstFlush == 0 || result == nil || result.Usage.OutputTokens != 1 {
					b.Fatalf("invalid stream result: %v", err)
				}
				firstFlush += w.firstFlush
			}
			b.ReportMetric(float64(firstFlush.Nanoseconds())/float64(b.N), "ns/first-flush")
		})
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
