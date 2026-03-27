package decoder

import (
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

type DecoderTier string

const (
	TierSigrok DecoderTier = "sigrok"
	TierNative DecoderTier = "native"
	TierJS     DecoderTier = "js"
)

type Decoder interface {
	ID() string
	Describe() DecoderInfo
	Decode(buf *hal.SampleBuffer, opts DecoderOptions) (*DecodeResult, error)
	DetectApplicability(buf *hal.SampleBuffer) float64
}

type DecoderInfo struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	RequiredChannels []ChannelRole   `json:"required_channels"`
	OptionalChannels []ChannelRole   `json:"optional_channels,omitempty"`
	Options          []DecoderOption `json:"options,omitempty"`
	Tier             DecoderTier     `json:"tier"`
}

type ChannelRole struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type DecoderOption struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Type        string   `json:"type"`
	Default     any      `json:"default"`
	EnumValues  []string `json:"enum_values,omitempty"`
}

type DecoderOptions struct {
	Channels map[string]int
	Options  map[string]any
}

type DecodeResult struct {
	Frames    []schema.Frame   `json:"frames"`
	Anomalies []schema.Anomaly `json:"anomalies"`
}
