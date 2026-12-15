package handler

import (
	"strings"
	"testing"

	"go.uber.org/zap"
)

// Measure the synchronous ingress gates before the account/slot lookup. The
// history includes tool declarations, large outputs and escaped shell text.
func BenchmarkResponsesIngressGates(b *testing.B) {
	const prefix = `{"model":"gpt-5","stream":true,"tools":[{"type":"function","name":"automation_update"},{"type":"function","name":"create_thread"}],"input":[`
	const call = `{"type":"function_call","name":"shell","call_id":"c"},{"type":"function_call_output","call_id":"c","output":"`
	const message = `{"type":"message","role":"user","content":"agent: review"}`
	for _, tc := range []struct{ name, input string }{
		{"short", message},
		{"text_1MiB", `{"role":"user","content":"` + strings.Repeat(`test`, 1<<18) + `"}`},
		{"tools_1MiB", strings.Repeat(call+strings.Repeat(`ok: example...\n`, 1024)+`"},`, 64) + message},
	} {
		b.Run(tc.name, func(b *testing.B) {
			body := []byte(prefix + tc.input + `]}`)
			h := &OpenAIGatewayHandler{}
			log := zap.NewNop()
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				fields := parseOpenAIResponsesIngressFields(body)
				normalized := normalizeCodexIngressOutputs(body, &fields, log)
				if !fields.ModelValid || !h.validateIngressToolOutputs(nil, normalized, &fields, log) {
					b.Fatal("valid request rejected")
				}
			}
		})
	}
}
