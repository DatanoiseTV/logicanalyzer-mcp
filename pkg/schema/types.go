package schema

type CaptureResult struct {
	Capture    CaptureInfo      `json:"capture"`
	Protocols  []ProtocolResult `json:"protocols"`
	Anomalies  []Anomaly        `json:"anomalies"`
	Statistics Statistics       `json:"statistics"`
	Session    SessionInfo      `json:"session"`
}

type CaptureInfo struct {
	ID           string            `json:"id"`
	Timestamp    string            `json:"timestamp"`
	Device       string            `json:"device"`
	SampleRateHz uint64            `json:"sample_rate_hz"`
	SampleCount  uint64            `json:"sample_count"`
	DurationNs   uint64            `json:"duration_ns"`
	Channels     []ChannelActivity `json:"channels"`
	Trigger      *TriggerInfo      `json:"trigger,omitempty"`
}

type ChannelActivity struct {
	ID     int    `json:"id"`
	Label  string `json:"label"`
	Active bool   `json:"active"`
}

type TriggerInfo struct {
	Type      string  `json:"type"`
	Condition string  `json:"condition"`
	FiredAtNs *uint64 `json:"fired_at_ns,omitempty"`
}

type ProtocolResult struct {
	Decoder     string         `json:"decoder"`
	DecoderTier string         `json:"decoder_tier"`
	Channels    map[string]int `json:"channels"`
	Options     map[string]any `json:"options,omitempty"`
	Frames      []Frame        `json:"frames"`
	FrameCount  int            `json:"frame_count"`
	ErrorCount  int            `json:"error_count"`
}

type Frame struct {
	Index      int            `json:"index"`
	StartNs    uint64         `json:"start_ns"`
	EndNs      uint64         `json:"end_ns"`
	Data       map[string]any `json:"data"`
	Annotation string         `json:"annotation"`
	Anomalies  []string       `json:"anomalies,omitempty"`
}

type Anomaly struct {
	Severity    string         `json:"severity"`
	Protocol    string         `json:"protocol"`
	FrameIndex  *int           `json:"frame_index,omitempty"`
	TimestampNs uint64         `json:"timestamp_ns"`
	Type        string         `json:"type"`
	Message     string         `json:"message"`
	Context     map[string]any `json:"context,omitempty"`
}

type Statistics struct {
	TotalFrames         int                      `json:"total_frames"`
	AnomalyCount        int                      `json:"anomaly_count"`
	AnomaliesBySeverity map[string]int           `json:"anomalies_by_severity"`
	ChannelActivity     []ChannelStats           `json:"channel_activity"`
	ProtocolSummary     map[string]ProtocolStats `json:"protocol_summary"`
	Timing              *TimingStats             `json:"timing,omitempty"`
}

type ChannelStats struct {
	ID          int      `json:"id"`
	Label       string   `json:"label"`
	EdgeCount   int      `json:"edge_count"`
	FrequencyHz *float64 `json:"frequency_hz,omitempty"`
	DutyCycle   *float64 `json:"duty_cycle,omitempty"`
}

type ProtocolStats struct {
	Transactions     int     `json:"transactions"`
	BytesTransferred int     `json:"bytes_transferred"`
	ErrorRate        float64 `json:"error_rate"`
}

type TimingStats struct {
	CaptureStartNs  uint64  `json:"capture_start_ns"`
	CaptureEndNs    uint64  `json:"capture_end_ns"`
	TriggerOffsetNs *uint64 `json:"trigger_offset_ns,omitempty"`
}

type SessionInfo struct {
	ID           string   `json:"id"`
	CaptureIndex int      `json:"capture_index"`
	Tags         []string `json:"tags"`
	Notes        string   `json:"notes"`
}
