package analysis

import (
	"fmt"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// FrameChange records a single field-level difference between two captures.
type FrameChange struct {
	Protocol   string
	FrameIndex int
	Field      string
	ValueA     string
	ValueB     string
}

// DiffResult summarises differences between two CaptureResult values.
type DiffResult struct {
	// FrameCountDelta is (b frame count) - (a frame count) for the matched protocol.
	FrameCountDelta   int
	ChangedFrames     []FrameChange
	NewAnomalies      []schema.Anomaly
	ResolvedAnomalies []schema.Anomaly
	Summary           string
}

// DiffCaptures compares two CaptureResult values.
//
// If protocol is non-empty only the ProtocolResult whose Decoder field matches
// is compared; otherwise the first protocol found in both captures is used.
// Anomaly sets are compared across the whole capture regardless of protocol.
func DiffCaptures(a, b schema.CaptureResult, protocol string) DiffResult {
	var result DiffResult

	protoA := findProtocol(a.Protocols, protocol)
	protoB := findProtocol(b.Protocols, protocol)

	if protoA != nil && protoB != nil {
		result.FrameCountDelta = protoB.FrameCount - protoA.FrameCount

		// Compare frames pairwise up to the length of the shorter list.
		decoderName := protoA.Decoder
		minLen := len(protoA.Frames)
		if len(protoB.Frames) < minLen {
			minLen = len(protoB.Frames)
		}
		for i := 0; i < minLen; i++ {
			fa := protoA.Frames[i]
			fb := protoB.Frames[i]
			changes := diffFrameData(decoderName, i, fa, fb)
			result.ChangedFrames = append(result.ChangedFrames, changes...)
		}
	} else if protoA == nil && protoB != nil {
		result.FrameCountDelta = protoB.FrameCount
	} else if protoA != nil && protoB == nil {
		result.FrameCountDelta = -protoA.FrameCount
	}

	// Anomaly diff: new anomalies in b, resolved anomalies no longer in b.
	result.NewAnomalies = anomaliesOnlyIn(b.Anomalies, a.Anomalies)
	result.ResolvedAnomalies = anomaliesOnlyIn(a.Anomalies, b.Anomalies)

	result.Summary = buildSummary(result)
	return result
}

// --------------------------------------------------------------------------
// helpers

// findProtocol returns a pointer to the first matching ProtocolResult.
// When name is empty the first entry is returned.
func findProtocol(protocols []schema.ProtocolResult, name string) *schema.ProtocolResult {
	for i := range protocols {
		if name == "" || protocols[i].Decoder == name {
			return &protocols[i]
		}
	}
	return nil
}

// diffFrameData compares two frames field by field and returns any changes.
func diffFrameData(protocol string, idx int, a, b schema.Frame) []FrameChange {
	var changes []FrameChange

	// Build unified key set.
	keys := map[string]struct{}{}
	for k := range a.Data {
		keys[k] = struct{}{}
	}
	for k := range b.Data {
		keys[k] = struct{}{}
	}

	for k := range keys {
		va := fmt.Sprintf("%v", a.Data[k])
		vb := fmt.Sprintf("%v", b.Data[k])
		if va != vb {
			changes = append(changes, FrameChange{
				Protocol:   protocol,
				FrameIndex: idx,
				Field:      k,
				ValueA:     va,
				ValueB:     vb,
			})
		}
	}

	// Also compare timing fields if they differ and are non-zero.
	if a.StartNs != b.StartNs {
		changes = append(changes, FrameChange{
			Protocol:   protocol,
			FrameIndex: idx,
			Field:      "start_ns",
			ValueA:     fmt.Sprintf("%d", a.StartNs),
			ValueB:     fmt.Sprintf("%d", b.StartNs),
		})
	}
	if a.EndNs != b.EndNs {
		changes = append(changes, FrameChange{
			Protocol:   protocol,
			FrameIndex: idx,
			Field:      "end_ns",
			ValueA:     fmt.Sprintf("%d", a.EndNs),
			ValueB:     fmt.Sprintf("%d", b.EndNs),
		})
	}
	if a.Annotation != b.Annotation {
		changes = append(changes, FrameChange{
			Protocol:   protocol,
			FrameIndex: idx,
			Field:      "annotation",
			ValueA:     a.Annotation,
			ValueB:     b.Annotation,
		})
	}

	return changes
}

// anomaliesOnlyIn returns anomalies that are present in x but not in y.
// Matching is done by (Type, Message) pair.
func anomaliesOnlyIn(x, y []schema.Anomaly) []schema.Anomaly {
	inY := map[string]struct{}{}
	for _, a := range y {
		inY[a.Type+"\x00"+a.Message] = struct{}{}
	}
	var out []schema.Anomaly
	for _, a := range x {
		if _, ok := inY[a.Type+"\x00"+a.Message]; !ok {
			out = append(out, a)
		}
	}
	return out
}

func buildSummary(r DiffResult) string {
	var parts []string
	if r.FrameCountDelta != 0 {
		parts = append(parts, fmt.Sprintf("frame count delta: %+d", r.FrameCountDelta))
	}
	if len(r.ChangedFrames) > 0 {
		parts = append(parts, fmt.Sprintf("%d changed frame(s)", len(r.ChangedFrames)))
	}
	if len(r.NewAnomalies) > 0 {
		parts = append(parts, fmt.Sprintf("%d new anomaly(ies)", len(r.NewAnomalies)))
	}
	if len(r.ResolvedAnomalies) > 0 {
		parts = append(parts, fmt.Sprintf("%d resolved anomaly(ies)", len(r.ResolvedAnomalies)))
	}
	if len(parts) == 0 {
		return "no differences"
	}
	return strings.Join(parts, "; ")
}
