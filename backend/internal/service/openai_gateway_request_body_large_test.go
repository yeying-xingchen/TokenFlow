package service

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Large histories put optional fields behind the input array. Compare the
// unchanged OAuth path and the cost of projecting the same request for compact.
func BenchmarkOpenAILargeRequestNormalization(b *testing.B) {
	const prefix = `{"model":"gpt-5.5","input":[{"role":"user","content":"ask"},{"type":"function_call_output","call_id":"c","output":"`
	const suffix = `"}],"instructions":"be concise","tools":[{"type":"function","name":"lookup"}],"parallel_tool_calls":true,"reasoning":{"effort":"high"},"service_tier":"priority","text":{"verbosity":"low"},"previous_response_id":"resp_1","store":false,"stream":true`
	body := prefix + strings.Repeat(`shell output..\n`, 1<<16) + suffix
	for _, tc := range []struct {
		name    string
		suffix  string
		compact bool
		changed bool
	}{
		{"oauth_clean", `}`, false, false},
		{"oauth_unsupported", `,"user":"x","metadata":{"key":1}}`, false, true},
		{"compact", `}`, true, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			request := []byte(body + tc.suffix)
			b.SetBytes(int64(len(request)))
			b.ReportAllocs()
			for b.Loop() {
				var out []byte
				var changed bool
				var err error
				if tc.compact {
					out, changed, err = normalizeOpenAICompactRequestBody(request)
				} else {
					out, changed, err = normalizeOpenAIPassthroughOAuthBody(request, false)
				}
				if changed != tc.changed || err != nil {
					b.Fatalf("changed=%t, error=%v", changed, err)
				}
				runtime.KeepAlive(out)
			}
		})
	}
}

func BenchmarkOpenAILargeHistorySessionHashes(b *testing.B) {
	const prefix = `{"model":"gpt-5.5","input":[{"role":"developer","content":"be concise"},{"role":"user","content":"ask"}`
	const output = `,{"type":"function_call_output","call_id":"c","output":"`
	body := []byte(prefix + strings.Repeat(output+strings.Repeat(`shell output..\n`, 1024)+`"}`, 64) + `]}`)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		current, legacy := deriveOpenAIBodySessionHashes(body, false)
		if current == "" || legacy == "" {
			b.Fatal("missing session hash")
		}
	}
}

func TestOpenAILargeHistorySessionHashes(t *testing.T) {
	for _, tc := range []struct {
		name, field, first, seed string
	}{
		{"chat", "messages", `{"role":"system","content":"abc"},{"r\u006fle":"user","content":"hi","content":"ignored"}`, `|system="abc"|first_user="hi"`},
		{"typed_prefix", "input", `{"role":"developer","type":"input_text","content":"a","text":"hi"},{"role":"system","content":"b"}`, `|system="a"|first_user=hi|system="b"`},
		{"typed_after_tool", "input", `{"type":"function_call"},{"role":"system","content":"ignored"},{"type":"input_text","text":"hi   "}`, `|first_user=hi   `},
		{"duplicate_content_key_fallback", "input", `{"role":"user","content":{"a":1,"\u0061":2}}`, `|first_user={"a":2}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"m","` + tc.field + `":[` + tc.first + `,{"role":"assistant","content":"` + strings.Repeat(`answer\n`, 1<<15) + `"},{"role":"developer","content":"reminder"},{"role":"user","content":"follow-up"}]}`)
			want := contentSessionSeedPrefix + "model=m" + tc.seed
			fields, _, ok := scanOpenAISessionRootFields(body)
			require.True(t, ok)
			require.Equal(t, want, deriveOpenAIContentSessionSeed(body))
			require.Equal(t, want, deriveOpenAIContentSessionSeedFallbackFromFields(fields))
			for _, grok := range []bool{false, true} {
				seed := want
				if grok {
					seed = grokStickyAffinitySeed(seed, body)
				}
				current, legacy := deriveOpenAISessionHashes(seed)
				gotCurrent, gotLegacy := deriveOpenAIBodySessionHashes(body, grok)
				require.Equal(t, current, gotCurrent)
				require.Equal(t, legacy, gotLegacy)
			}
		})
	}
}

func TestStripOpenAIResponsesInputNamespacesEscapedHistory(t *testing.T) {
	for _, raw := range []string{
		`{"tools":[{"type":"namespace"}],"input":[{"\u006Eamespace":"drop","id":9007199254740993}]}`,
		`{"input":[{"type":"function_call","namespa\u0063e":null,"content":"\\u0061"}],"tools":[{"type":"namespace"}]}`,
		`{"tools":[{"type":"namespace"}],"input":[{"n\u0061mespace":"first","namespac\u0065":"second"}],"input":[{"namespace":"ignored"}]}`,
		`{"tools":[{"type":"namespace"}],"input":[{"content":"\u001b[0m\n\\u0061"}]}`,
		`{"input":[{"\u006eamespace":"no literal gate"}]}`,
	} {
		for _, keep := range []bool{false, true} {
			want, got := stripBoth(t, raw, keep)
			require.Equal(t, want, got, raw)
		}
	}
}

// Preserve the old projection as a byte-for-byte reference, including key
// order, the first occurrence of a duplicate key, and lenient input handling.
func referenceOpenAICompactProjection(t *testing.T, body []byte) []byte {
	t.Helper()
	out := []byte(`{}`)
	for _, field := range []string{"model", "input", "instructions", "tools", "parallel_tool_calls", "reasoning", "service_tier", "text", "previous_response_id"} {
		if value := gjson.GetBytes(body, field); value.Exists() {
			var err error
			out, err = sjson.SetRawBytes(out, field, []byte(value.Raw))
			require.NoError(t, err)
		}
	}
	out, _, err := normalizeOpenAIParallelToolCallsWithoutTools(out, false)
	require.NoError(t, err)
	if bytes.Equal(bytes.TrimSpace(body), out) {
		return body
	}
	return out
}

func TestOpenAICompactProjectionMatchesSequential(t *testing.T) {
	for _, raw := range []string{
		` {"model":"gpt-5.5","input":[]} `,
		` {"stream":true,"service_tier":"auto","inpu\u0074":[ {"index":9007199254740993} ],"model":"gpt-5.5","input":null}`,
		`{"tools":null,"parallel_tool_calls":true,"input":[{"type":"additional_tools","tools":[{"type":"function"}]}]}`,
		`{"input":"quoted \"text\"","tools":[],"parallel_tool_calls":false,"reasoning":null,"text":{"format":{}},"instructions":"\u4f60\u597d"}`,
		`{"input":null,"input":"ignored","model":false,"model":"ignored","previous_response_id":123,"unknown":[]}`,
		`{"input":[{"type":"message","model":"nested"}],"other":{"tools":[]}}`,
		`{"model":"gpt"}{"input":"trailing"}`,
		`garbage{"input":"value"}`,
		`[1,2]`, ` { } `,
	} {
		body := []byte(raw)
		want := referenceOpenAICompactProjection(t, body)
		out, changed, err := normalizeOpenAICompactRequestBody(body)
		require.NoError(t, err, raw)
		require.Equal(t, raw, string(body))
		require.Equal(t, want, out, raw)
		require.Equal(t, !bytes.Equal(want, body), changed, raw)
		if !changed {
			require.Same(t, &body[0], &out[0])
		}
	}
}
