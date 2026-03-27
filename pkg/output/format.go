package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// DecoderSummary is a simplified decoder info for display.
type DecoderSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tier        string `json:"tier"`
	Description string `json:"description"`
}

// FormatJSON writes a value as indented JSON.
func FormatJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// FormatTable writes a CaptureResult as a human-readable table.
func FormatTable(w io.Writer, result schema.CaptureResult) {
	fmt.Fprintf(w, "Capture: %s\n", result.Capture.ID)
	fmt.Fprintf(w, "Device:  %s\n", result.Capture.Device)
	if result.Capture.SampleRateHz > 0 {
		fmt.Fprintf(w, "Rate:    %s\n", formatRate(result.Capture.SampleRateHz))
	}
	if result.Capture.DurationNs > 0 {
		fmt.Fprintf(w, "Duration: %s\n", formatDuration(result.Capture.DurationNs))
	}
	fmt.Fprintln(w)

	// Protocols
	for _, proto := range result.Protocols {
		fmt.Fprintf(w, "Protocol: %s (%d frames, %d errors)\n", proto.Decoder, proto.FrameCount, proto.ErrorCount)

		if len(proto.Frames) > 0 {
			tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
			fmt.Fprintf(tw, "  #\tTime\tData\tAnnotation\n")
			fmt.Fprintf(tw, "  -\t----\t----\t----------\n")
			limit := len(proto.Frames)
			if limit > 50 {
				limit = 50
			}
			for _, f := range proto.Frames[:limit] {
				dataStr := formatData(f.Data)
				fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\n", f.Index, formatNs(f.StartNs), dataStr, f.Annotation)
			}
			tw.Flush()
			if len(proto.Frames) > 50 {
				fmt.Fprintf(w, "  ... and %d more frames\n", len(proto.Frames)-50)
			}
		}
		fmt.Fprintln(w)
	}

	// Anomalies
	if len(result.Anomalies) > 0 {
		fmt.Fprintf(w, "Anomalies (%d):\n", len(result.Anomalies))
		for _, a := range result.Anomalies {
			fmt.Fprintf(w, "  [%s] %s: %s\n", a.Severity, a.Type, a.Message)
		}
		fmt.Fprintln(w)
	}

	// Statistics
	fmt.Fprintf(w, "Total frames: %d, Anomalies: %d\n", result.Statistics.TotalFrames, result.Statistics.AnomalyCount)
}

// FormatCSV writes decoded frames as CSV.
func FormatCSV(w io.Writer, result schema.CaptureResult) {
	for _, proto := range result.Protocols {
		if len(proto.Frames) == 0 {
			continue
		}
		// Collect all data keys
		keys := collectKeys(proto.Frames)
		header := append([]string{"index", "start_ns", "end_ns"}, keys...)
		fmt.Fprintln(w, strings.Join(header, ","))

		for _, f := range proto.Frames {
			vals := []string{
				fmt.Sprintf("%d", f.Index),
				fmt.Sprintf("%d", f.StartNs),
				fmt.Sprintf("%d", f.EndNs),
			}
			for _, k := range keys {
				if v, ok := f.Data[k]; ok {
					vals = append(vals, fmt.Sprintf("%v", v))
				} else {
					vals = append(vals, "")
				}
			}
			fmt.Fprintln(w, strings.Join(vals, ","))
		}
	}
}

// FormatDecoderList writes a list of decoders.
func FormatDecoderList(w io.Writer, decoders []DecoderSummary) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\tName\tTier\tDescription\n")
	fmt.Fprintf(tw, "--\t----\t----\t-----------\n")
	for _, d := range decoders {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", d.ID, d.Name, d.Tier, d.Description)
	}
	tw.Flush()
}

// FormatChannelSurvey writes channel activity results.
func FormatChannelSurvey(w io.Writer, stats []schema.ChannelStats) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "CH\tLabel\tEdges\tFrequency\tDuty\n")
	fmt.Fprintf(tw, "--\t-----\t-----\t---------\t----\n")
	for _, s := range stats {
		freq := "-"
		if s.FrequencyHz != nil {
			freq = formatRate(uint64(*s.FrequencyHz))
		}
		duty := "-"
		if s.DutyCycle != nil {
			duty = fmt.Sprintf("%.1f%%", *s.DutyCycle*100)
		}
		label := s.Label
		if label == "" {
			label = fmt.Sprintf("CH%d", s.ID)
		}
		fmt.Fprintf(tw, "%d\t%s\t%d\t%s\t%s\n", s.ID, label, s.EdgeCount, freq, duty)
	}
	tw.Flush()
}

func formatRate(hz uint64) string {
	if hz >= 1_000_000 {
		return fmt.Sprintf("%.1f MHz", float64(hz)/1_000_000)
	}
	if hz >= 1_000 {
		return fmt.Sprintf("%.1f kHz", float64(hz)/1_000)
	}
	return fmt.Sprintf("%d Hz", hz)
}

func formatDuration(ns uint64) string {
	if ns >= 1_000_000_000 {
		return fmt.Sprintf("%.2f s", float64(ns)/1_000_000_000)
	}
	if ns >= 1_000_000 {
		return fmt.Sprintf("%.2f ms", float64(ns)/1_000_000)
	}
	if ns >= 1_000 {
		return fmt.Sprintf("%.2f us", float64(ns)/1_000)
	}
	return fmt.Sprintf("%d ns", ns)
}

func formatNs(ns uint64) string {
	return formatDuration(ns)
}

func formatData(data map[string]any) string {
	if len(data) == 0 {
		return ""
	}
	parts := make([]string, 0, len(data))
	for k, v := range data {
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	return strings.Join(parts, " ")
}

func collectKeys(frames []schema.Frame) []string {
	seen := make(map[string]bool)
	var keys []string
	for _, f := range frames {
		for k := range f.Data {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys
}
