package basispoints

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestTextStreamRenumbersAfterWithheldEvents(t *testing.T) {
	const sse = `data: {"type":"response.function_call_arguments.delta","sequence_number":1,"delta":"hidden"}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"a\n中","sequence_number":88,"output_index":0,"logprobs":[],"obfuscation":"x"}` + "\r\n\r\n" +
		`data: {"type":"response.reasoning_summary_text.delta","delta":"think","summary_index":0}` + "\n\n" +
		`data: {"type":"response.output_text.delta",` + "\ndata: \"delta\":\"multi\"}\n\n" +
		`data: {"type":"response.output_text.delta","delta":"hi","usage":{"output_tokens":3}}` + "\n\n" +
		`data: {"type":"response.completed","response":{"status":"completed","output":[]}}` + "\n\n"
	b := &Bridge{clientStream: true, Effort: "medium"}
	var out bytes.Buffer
	require.NoError(t, b.transformWithRepairs(context.Background(), strings.NewReader(sse), &out, nil, nil))
	require.NotContains(t, out.String(), "hidden")
	var frames [][]byte
	require.NoError(t, readEvents(&out, func(name string, data []byte) error {
		require.True(t, gjson.ValidBytes(data))
		require.Equal(t, name, gjson.GetBytes(data, "type").String())
		require.Equal(t, len(frames), int(gjson.GetBytes(data, "sequence_number").Int()))
		frames = append(frames, data)
		return nil
	}))
	require.Len(t, frames, 5)
	require.Equal(t, "a\n中", gjson.GetBytes(frames[0], "delta").String())
	require.Equal(t, "x", gjson.GetBytes(frames[0], "obfuscation").String())
	require.Equal(t, "[]", gjson.GetBytes(frames[0], "logprobs").Raw)
	require.Equal(t, "think", gjson.GetBytes(frames[1], "delta").String())
	require.Equal(t, "multi", gjson.GetBytes(frames[2], "delta").String())
	require.Equal(t, int64(3), gjson.GetBytes(frames[3], "usage.output_tokens").Int())
}

func BenchmarkBasispointsTextStream(b *testing.B) {
	const delta = "event: response.output_text.delta\n" + `data: {"type":"response.output_text.delta","delta":"token","sequence_number":8,"item_id":"msg_1","output_index":0,"content_index":0}` + "\n\n"
	const terminal = `data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[],"usage":{"input_tokens":12,"output_tokens":128}}}` + "\n\n"
	sse := strings.Repeat(delta, 128) + terminal
	b.SetBytes(int64(len(sse)))
	b.ReportAllocs()
	for b.Loop() {
		bridge := &Bridge{clientStream: true, Effort: "medium"}
		if err := bridge.transformWithRepairs(context.Background(), strings.NewReader(sse), io.Discard, nil, nil); err != nil {
			b.Fatal(err)
		}
	}
}
