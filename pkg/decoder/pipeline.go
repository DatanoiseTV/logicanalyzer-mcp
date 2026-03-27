package decoder

import (
	"fmt"
	"sort"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// DecodeRequest specifies which decoder to run and how to configure it.
type DecodeRequest struct {
	DecoderID string
	Channels  map[string]int
	Options   map[string]any
}

// AutoDetectSuggestion holds a decoder recommendation returned by AutoDetect.
type AutoDetectSuggestion struct {
	DecoderID  string
	Name       string
	Confidence float64
}

// Pipeline runs one or more decoders against a SampleBuffer.
type Pipeline struct {
	decoders map[string]Decoder
}

// NewPipeline creates a Pipeline from the given decoder slice.
func NewPipeline(decoders []Decoder) *Pipeline {
	p := &Pipeline{decoders: make(map[string]Decoder, len(decoders))}
	for _, dec := range decoders {
		p.decoders[dec.ID()] = dec
	}
	return p
}

// AddDecoder adds (or replaces) a decoder in the pipeline.
func (p *Pipeline) AddDecoder(dec Decoder) {
	p.decoders[dec.ID()] = dec
}

// Decode runs each request against the matching decoder and returns a
// ProtocolResult per request. It returns an error only if a requested decoder
// is not registered; individual decode errors are surfaced as anomalies.
func (p *Pipeline) Decode(buf *hal.SampleBuffer, requests []DecodeRequest) ([]schema.ProtocolResult, error) {
	results := make([]schema.ProtocolResult, 0, len(requests))

	for _, req := range requests {
		dec, ok := p.decoders[req.DecoderID]
		if !ok {
			return nil, fmt.Errorf("decoder %q not found", req.DecoderID)
		}

		opts := DecoderOptions{
			Channels: req.Channels,
			Options:  req.Options,
		}

		decodeResult, err := dec.Decode(buf, opts)

		info := dec.Describe()
		pr := schema.ProtocolResult{
			Decoder:     req.DecoderID,
			DecoderTier: string(info.Tier),
			Channels:    req.Channels,
			Options:     req.Options,
		}

		if err != nil {
			pr.Frames = []schema.Frame{}
			pr.ErrorCount = 1
		} else if decodeResult != nil {
			pr.Frames = decodeResult.Frames
			pr.FrameCount = len(decodeResult.Frames)
			for _, a := range decodeResult.Anomalies {
				if a.Severity == "error" {
					pr.ErrorCount++
				}
			}
		}

		results = append(results, pr)
	}

	return results, nil
}

// AutoDetect runs DetectApplicability on all registered decoders and returns
// suggestions with confidence > 0.1, sorted by confidence descending.
func (p *Pipeline) AutoDetect(buf *hal.SampleBuffer) []AutoDetectSuggestion {
	var suggestions []AutoDetectSuggestion

	for _, dec := range p.decoders {
		confidence := dec.DetectApplicability(buf)
		if confidence > 0.1 {
			info := dec.Describe()
			suggestions = append(suggestions, AutoDetectSuggestion{
				DecoderID:  dec.ID(),
				Name:       info.Name,
				Confidence: confidence,
			})
		}
	}

	sort.Slice(suggestions, func(i, j int) bool {
		return suggestions[i].Confidence > suggestions[j].Confidence
	})

	return suggestions
}

// ListDecoders returns DecoderInfo for all registered decoders.
func (p *Pipeline) ListDecoders() []DecoderInfo {
	infos := make([]DecoderInfo, 0, len(p.decoders))
	for _, dec := range p.decoders {
		infos = append(infos, dec.Describe())
	}
	return infos
}
