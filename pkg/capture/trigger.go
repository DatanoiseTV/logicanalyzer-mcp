package capture

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// TriggerResult holds where and why a trigger fired.
type TriggerResult struct {
	Fired       bool   // whether the trigger condition was met
	SampleIndex uint64 // sample index where trigger fired
	TimestampNs uint64 // timestamp of trigger point
	Reason      string // human-readable description
}

// EvaluateTrigger finds the first sample index where a trigger condition is met.
func EvaluateTrigger(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if buf == nil || buf.NumSamples == 0 {
		return TriggerResult{Reason: "empty buffer"}
	}

	switch cfg.Type {
	case "edge":
		return evaluateEdgeTrigger(buf, cfg)
	case "pattern":
		return evaluatePatternTrigger(buf, cfg)
	case "timeout":
		return evaluateTimeoutTrigger(buf, cfg)
	case "compound":
		return evaluateCompoundTrigger(buf, cfg)
	default:
		return TriggerResult{Reason: fmt.Sprintf("unknown trigger type: %q", cfg.Type)}
	}
}

// evaluateEdgeTrigger finds the first rising, falling, or either edge on cfg.Channel.
func evaluateEdgeTrigger(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if cfg.Channel < 0 || cfg.Channel >= buf.NumChannels {
		return TriggerResult{Reason: fmt.Sprintf("channel %d out of range", cfg.Channel)}
	}

	prev := buf.Sample(cfg.Channel, 0)
	for i := uint64(1); i < buf.NumSamples; i++ {
		curr := buf.Sample(cfg.Channel, i)
		if curr == prev {
			continue
		}
		isRising := curr == 1 && prev == 0
		isFalling := curr == 0 && prev == 1

		matched := false
		var reason string
		switch cfg.Edge {
		case "rising":
			matched = isRising
			reason = fmt.Sprintf("rising edge on channel %d", cfg.Channel)
		case "falling":
			matched = isFalling
			reason = fmt.Sprintf("falling edge on channel %d", cfg.Channel)
		case "either", "":
			matched = isRising || isFalling
			if isRising {
				reason = fmt.Sprintf("rising edge on channel %d", cfg.Channel)
			} else {
				reason = fmt.Sprintf("falling edge on channel %d", cfg.Channel)
			}
		}

		if matched {
			return TriggerResult{
				Fired:       true,
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Reason:      reason,
			}
		}
		prev = curr
	}

	return TriggerResult{Reason: fmt.Sprintf("no %s edge found on channel %d", cfg.Edge, cfg.Channel)}
}

// evaluatePatternTrigger finds the first sample where the specified channels
// match the given pattern. Pattern chars: '1' = high, '0' = low, 'X'/'x' = don't care.
// cfg.Channels and cfg.Pattern must have the same length.
func evaluatePatternTrigger(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if len(cfg.Channels) == 0 || len(cfg.Pattern) == 0 {
		return TriggerResult{Reason: "pattern trigger requires channels and pattern"}
	}
	if len(cfg.Channels) != len(cfg.Pattern) {
		return TriggerResult{Reason: fmt.Sprintf("channels length (%d) != pattern length (%d)", len(cfg.Channels), len(cfg.Pattern))}
	}

	for i := uint64(0); i < buf.NumSamples; i++ {
		if matchPattern(buf, cfg.Channels, cfg.Pattern, i) {
			return TriggerResult{
				Fired:       true,
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Reason:      fmt.Sprintf("pattern %q matched at sample %d", cfg.Pattern, i),
			}
		}
	}

	return TriggerResult{Reason: fmt.Sprintf("pattern %q not found", cfg.Pattern)}
}

// matchPattern returns true if all channel/pattern pairs match at the given sample index.
func matchPattern(buf *hal.SampleBuffer, channels []int, pattern string, sampleIdx uint64) bool {
	for j, ch := range channels {
		p := pattern[j]
		if p == 'X' || p == 'x' {
			continue
		}
		val := buf.Sample(ch, sampleIdx)
		if p == '1' && val != 1 {
			return false
		}
		if p == '0' && val != 0 {
			return false
		}
	}
	return true
}

// evaluateTimeoutTrigger finds the first sample where cfg.Channel has been
// idle (no edges) for at least cfg.IdleMs milliseconds.
func evaluateTimeoutTrigger(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if buf.SampleRate == 0 {
		return TriggerResult{Reason: "timeout trigger requires non-zero sample rate"}
	}

	// Convert idle time to samples.
	idleSamples := uint64(cfg.IdleMs * float64(buf.SampleRate) / 1000.0)
	if idleSamples == 0 {
		idleSamples = 1
	}

	// Find the last edge on the channel, then check if idleSamples elapse after it.
	lastEdgeSample := uint64(0)
	prev := buf.Sample(cfg.Channel, 0)
	lastEdgeFound := false

	for i := uint64(1); i < buf.NumSamples; i++ {
		curr := buf.Sample(cfg.Channel, i)
		if curr != prev {
			lastEdgeSample = i
			lastEdgeFound = true
			prev = curr
		}
		// Check if we've been idle for idleSamples since the last edge.
		var idleStart uint64
		if lastEdgeFound {
			idleStart = lastEdgeSample
		} else {
			idleStart = 0
		}
		if i >= idleStart+idleSamples {
			triggerIdx := idleStart + idleSamples
			return TriggerResult{
				Fired:       true,
				SampleIndex: triggerIdx,
				TimestampNs: buf.TimestampNs(triggerIdx),
				Reason:      fmt.Sprintf("channel %d idle for %.3fms (since sample %d)", cfg.Channel, cfg.IdleMs, idleStart),
			}
		}
	}

	return TriggerResult{Reason: fmt.Sprintf("channel %d never idle for %.3fms", cfg.Channel, cfg.IdleMs)}
}

// evaluateCompoundTrigger evaluates AND, OR, or sequence combinations of sub-conditions.
func evaluateCompoundTrigger(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if len(cfg.Conditions) == 0 {
		return TriggerResult{Reason: "compound trigger requires at least one condition"}
	}

	switch cfg.Operator {
	case "or":
		return evaluateCompoundOR(buf, cfg)
	case "and":
		return evaluateCompoundAND(buf, cfg)
	case "sequence":
		return evaluateCompoundSequence(buf, cfg)
	default:
		return TriggerResult{Reason: fmt.Sprintf("unknown compound operator: %q", cfg.Operator)}
	}
}

// evaluateCompoundOR fires on whichever sub-condition fires first (lowest SampleIndex).
func evaluateCompoundOR(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	best := TriggerResult{}
	for i, cond := range cfg.Conditions {
		r := EvaluateTrigger(buf, cond)
		if r.Fired {
			if !best.Fired || r.SampleIndex < best.SampleIndex {
				best = r
				best.Reason = fmt.Sprintf("OR condition %d: %s", i, r.Reason)
			}
		}
	}
	if !best.Fired {
		best.Reason = "no OR condition fired"
	}
	return best
}

// evaluateCompoundAND fires at the first sample where all sub-conditions are
// simultaneously satisfied. For edge/pattern sub-triggers this means all
// conditions independently fire at or before the same sample.
func evaluateCompoundAND(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	// Collect the sample index each condition first fires at.
	fireIdxs := make([]uint64, len(cfg.Conditions))
	for i, cond := range cfg.Conditions {
		r := EvaluateTrigger(buf, cond)
		if !r.Fired {
			return TriggerResult{Reason: fmt.Sprintf("AND condition %d did not fire: %s", i, r.Reason)}
		}
		fireIdxs[i] = r.SampleIndex
	}

	// The AND fires at the maximum sample index (all conditions have fired by then).
	maxIdx := fireIdxs[0]
	for _, idx := range fireIdxs[1:] {
		if idx > maxIdx {
			maxIdx = idx
		}
	}

	return TriggerResult{
		Fired:       true,
		SampleIndex: maxIdx,
		TimestampNs: buf.TimestampNs(maxIdx),
		Reason:      fmt.Sprintf("AND: all %d conditions met by sample %d", len(cfg.Conditions), maxIdx),
	}
}

// evaluateCompoundSequence fires when condition[0] fires, then condition[1] fires
// within cfg.TimeoutUs microseconds after condition[0].
// Only the first two conditions are evaluated (A then B).
func evaluateCompoundSequence(buf *hal.SampleBuffer, cfg hal.TriggerConfig) TriggerResult {
	if len(cfg.Conditions) < 2 {
		return TriggerResult{Reason: "sequence trigger requires at least 2 conditions"}
	}

	// Find condition A.
	rA := EvaluateTrigger(buf, cfg.Conditions[0])
	if !rA.Fired {
		return TriggerResult{Reason: fmt.Sprintf("sequence condition A did not fire: %s", rA.Reason)}
	}

	// Determine the window: from rA.SampleIndex+1 to rA.SampleIndex + timeoutSamples.
	var timeoutSamples uint64
	if cfg.TimeoutUs > 0 && buf.SampleRate > 0 {
		timeoutSamples = uint64(cfg.TimeoutUs * float64(buf.SampleRate) / 1_000_000.0)
	} else {
		// No timeout: search to end of buffer.
		timeoutSamples = buf.NumSamples
	}
	windowEnd := rA.SampleIndex + timeoutSamples
	if windowEnd > buf.NumSamples {
		windowEnd = buf.NumSamples
	}

	// Build a sub-buffer view by scanning condition B within the window.
	// We do this by scanning condition B's trigger type manually from rA+1.
	condB := cfg.Conditions[1]

	// Find condition B starting after A fired.
	for i := rA.SampleIndex + 1; i < windowEnd; i++ {
		// For each candidate start, evaluate condition B on the slice starting at i.
		// We evaluate B on the full buffer and check if it fires within the window.
		rB := evaluateTriggerFrom(buf, condB, i)
		if rB.Fired && rB.SampleIndex < windowEnd {
			return TriggerResult{
				Fired:       true,
				SampleIndex: rB.SampleIndex,
				TimestampNs: buf.TimestampNs(rB.SampleIndex),
				Reason:      fmt.Sprintf("sequence: A at sample %d, B at sample %d", rA.SampleIndex, rB.SampleIndex),
			}
		}
	}

	return TriggerResult{Reason: fmt.Sprintf("sequence: condition B did not fire within %.1fus after sample %d", cfg.TimeoutUs, rA.SampleIndex)}
}

// evaluateTriggerFrom evaluates a trigger condition starting from a given sample index.
// This is used for sequence trigger evaluation to find condition B after condition A.
func evaluateTriggerFrom(buf *hal.SampleBuffer, cfg hal.TriggerConfig, startIdx uint64) TriggerResult {
	if startIdx >= buf.NumSamples {
		return TriggerResult{Reason: "start index out of range"}
	}

	switch cfg.Type {
	case "edge":
		return evaluateEdgeTriggerFrom(buf, cfg, startIdx)
	case "pattern":
		return evaluatePatternTriggerFrom(buf, cfg, startIdx)
	default:
		// For other types, fall back to full evaluation and filter.
		r := EvaluateTrigger(buf, cfg)
		if r.Fired && r.SampleIndex >= startIdx {
			return r
		}
		return TriggerResult{Reason: "trigger did not fire after start index"}
	}
}

func evaluateEdgeTriggerFrom(buf *hal.SampleBuffer, cfg hal.TriggerConfig, startIdx uint64) TriggerResult {
	if startIdx == 0 {
		return evaluateEdgeTrigger(buf, cfg)
	}
	// Use the sample just before startIdx as "prev" to detect the first edge at startIdx.
	prev := buf.Sample(cfg.Channel, startIdx-1)
	for i := startIdx; i < buf.NumSamples; i++ {
		curr := buf.Sample(cfg.Channel, i)
		if curr == prev {
			continue
		}
		isRising := curr == 1 && prev == 0
		isFalling := curr == 0 && prev == 1

		matched := false
		var reason string
		switch cfg.Edge {
		case "rising":
			matched = isRising
			reason = fmt.Sprintf("rising edge on channel %d", cfg.Channel)
		case "falling":
			matched = isFalling
			reason = fmt.Sprintf("falling edge on channel %d", cfg.Channel)
		case "either", "":
			matched = isRising || isFalling
			if isRising {
				reason = fmt.Sprintf("rising edge on channel %d", cfg.Channel)
			} else {
				reason = fmt.Sprintf("falling edge on channel %d", cfg.Channel)
			}
		}

		if matched {
			return TriggerResult{
				Fired:       true,
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Reason:      reason,
			}
		}
		prev = curr
	}
	return TriggerResult{Reason: fmt.Sprintf("no %s edge found on channel %d from sample %d", cfg.Edge, cfg.Channel, startIdx)}
}

func evaluatePatternTriggerFrom(buf *hal.SampleBuffer, cfg hal.TriggerConfig, startIdx uint64) TriggerResult {
	if len(cfg.Channels) == 0 || len(cfg.Pattern) == 0 {
		return TriggerResult{Reason: "pattern trigger requires channels and pattern"}
	}
	for i := startIdx; i < buf.NumSamples; i++ {
		if matchPattern(buf, cfg.Channels, cfg.Pattern, i) {
			return TriggerResult{
				Fired:       true,
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Reason:      fmt.Sprintf("pattern %q matched at sample %d", cfg.Pattern, i),
			}
		}
	}
	return TriggerResult{Reason: fmt.Sprintf("pattern %q not found from sample %d", cfg.Pattern, startIdx)}
}
