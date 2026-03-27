package analysis

import (
	"math"
	"sort"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// TimingQuery describes which edge pair to measure.
type TimingQuery struct {
	FromChannel   int
	FromEdge      decoder.EdgeDirection
	ToChannel     int
	ToEdge        decoder.EdgeDirection
	MaxIntervalNs uint64 // 0 means no limit
}

// TimingOutlier records a single interval that is more than 3σ from the mean.
type TimingOutlier struct {
	Index       int
	ValueNs     float64
	TimestampNs uint64
}

// TimingResult holds statistical measurements over a set of edge intervals.
type TimingResult struct {
	Count    int
	MinNs    float64
	MaxNs    float64
	MeanNs   float64
	MedianNs float64
	StddevNs float64
	Outliers []TimingOutlier
}

// MeasureTiming measures intervals between edge pairs described by q.
//
// When FromChannel == ToChannel and FromEdge == ToEdge the function measures
// the period between consecutive matching edges on the same channel.
// Otherwise it finds, for each "from" edge, the next "to" edge (on the
// possibly different channel) and records that interval.
//
// Intervals larger than MaxIntervalNs are skipped when MaxIntervalNs > 0.
func MeasureTiming(buf *hal.SampleBuffer, q TimingQuery) TimingResult {
	if buf == nil {
		return TimingResult{}
	}

	fromEdges := filterEdges(decoder.DetectEdges(buf, q.FromChannel), q.FromEdge)

	sameSource := q.FromChannel == q.ToChannel && q.FromEdge == q.ToEdge

	var intervals []float64
	var timestamps []uint64

	if sameSource {
		// Measure period between consecutive matching edges.
		for i := 1; i < len(fromEdges); i++ {
			dt := fromEdges[i].TimestampNs - fromEdges[i-1].TimestampNs
			if q.MaxIntervalNs > 0 && dt > q.MaxIntervalNs {
				continue
			}
			intervals = append(intervals, float64(dt))
			timestamps = append(timestamps, fromEdges[i-1].TimestampNs)
		}
	} else {
		toEdges := filterEdges(decoder.DetectEdges(buf, q.ToChannel), q.ToEdge)
		toIdx := 0
		for _, from := range fromEdges {
			// Advance to the first "to" edge that comes after this "from" edge.
			for toIdx < len(toEdges) && toEdges[toIdx].TimestampNs <= from.TimestampNs {
				toIdx++
			}
			if toIdx >= len(toEdges) {
				break
			}
			dt := toEdges[toIdx].TimestampNs - from.TimestampNs
			if q.MaxIntervalNs > 0 && dt > q.MaxIntervalNs {
				continue
			}
			intervals = append(intervals, float64(dt))
			timestamps = append(timestamps, from.TimestampNs)
		}
	}

	if len(intervals) == 0 {
		return TimingResult{}
	}

	return computeStats(intervals, timestamps)
}

// filterEdges returns only the edges matching the given direction.
func filterEdges(edges []decoder.Edge, dir decoder.EdgeDirection) []decoder.Edge {
	out := edges[:0:0]
	for _, e := range edges {
		if e.Direction == dir {
			out = append(out, e)
		}
	}
	return out
}

// computeStats calculates min, max, mean, median, stddev and detects outliers.
func computeStats(intervals []float64, timestamps []uint64) TimingResult {
	n := len(intervals)

	minVal := intervals[0]
	maxVal := intervals[0]
	sum := 0.0
	for _, v := range intervals {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
		sum += v
	}
	mean := sum / float64(n)

	// Standard deviation.
	variance := 0.0
	for _, v := range intervals {
		d := v - mean
		variance += d * d
	}
	stddev := math.Sqrt(variance / float64(n))

	// Median — work on a sorted copy.
	sorted := make([]float64, n)
	copy(sorted, intervals)
	sort.Float64s(sorted)
	var median float64
	if n%2 == 0 {
		median = (sorted[n/2-1] + sorted[n/2]) / 2
	} else {
		median = sorted[n/2]
	}

	// Outliers: more than 3σ from the mean.
	var outliers []TimingOutlier
	threshold := 3 * stddev
	for i, v := range intervals {
		if math.Abs(v-mean) > threshold {
			ts := uint64(0)
			if i < len(timestamps) {
				ts = timestamps[i]
			}
			outliers = append(outliers, TimingOutlier{
				Index:       i,
				ValueNs:     v,
				TimestampNs: ts,
			})
		}
	}

	return TimingResult{
		Count:    n,
		MinNs:    minVal,
		MaxNs:    maxVal,
		MeanNs:   mean,
		MedianNs: median,
		StddevNs: stddev,
		Outliers: outliers,
	}
}
