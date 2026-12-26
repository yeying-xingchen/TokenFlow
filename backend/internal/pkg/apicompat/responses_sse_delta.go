package apicompat

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

// ParsePlainResponsesDelta recognizes only self-contained, non-empty deltas. A
// single walk proves that no response, usage, tool, model or extension fields
// need handling. Unknown shapes must take the full compatibility path, even if
// the SSE event name looks like an ordinary text delta.
func ParsePlainResponsesDelta(data string) (ResponsesStreamEvent, bool) {
	var event ResponsesStreamEvent
	if len(data) > 4096 || !strings.Contains(data, `.delta"`) || !gjson.Valid(data) || !utf8.ValidString(data) {
		return event, false
	}
	valid := true
	var seen uint16
	gjson.Parse(data).ForEach(func(key, value gjson.Result) bool {
		// Only unambiguous literal fields are safe to patch in place by
		// name (e.g. renumbering a delta after withholding tool events).
		if len(key.Raw) != len(key.Str)+2 {
			valid = false
			return false
		}
		var field uint16
		switch key.Str {
		case "type":
			field = 1 << 0
			switch value.Str {
			case "response.output_text.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta":
				event.Type = value.Str
			default:
				valid = false
			}
		case "delta":
			field = 1 << 1
			valid = value.Str != "" && !strings.Contains(value.Raw, `\u`)
			event.Delta = value.Str
		case "item_id":
			field = 1 << 2
			valid = value.Type == gjson.String && !strings.Contains(value.Raw, `\u`)
			event.ItemID = value.Str
		case "sequence_number", "output_index", "content_index", "summary_index":
			n, err := strconv.Atoi(value.Raw)
			valid = err == nil
			switch key.Str {
			case "sequence_number":
				field = 1 << 3
				event.SequenceNumber = n
			case "output_index":
				field = 1 << 4
				event.OutputIndex = n
			case "content_index":
				field = 1 << 5
				event.ContentIndex = n
			case "summary_index":
				field = 1 << 6
				event.SummaryIndex = n
			}
		case "logprobs":
			field = 1 << 7
			valid = value.Raw == "[]" || value.Type == gjson.Null
		case "obfuscation":
			field = 1 << 8
			valid = value.Type == gjson.String
		default:
			valid = false
		}
		valid = valid && seen&field == 0
		seen |= field
		return valid
	})
	return event, valid && event.Type != "" && event.Delta != ""
}
