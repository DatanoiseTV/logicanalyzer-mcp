package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analyzer"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdCapture(args []string) {
	fs := flag.NewFlagSet("capture", flag.ExitOnError)
	channels := fs.String("channels", "", "Channels to capture (e.g. 0,1,2)")
	labels := fs.String("labels", "", "Channel labels (e.g. CLK,MOSI,CS)")
	rate := fs.String("rate", "auto", "Sample rate (e.g. 10MHz, auto)")
	duration := fs.String("duration", "500ms", "Capture duration")
	decodeProto := fs.String("decode", "", "Protocol to decode after capture")
	decodeOpt := fs.String("decode-opt", "", "Decoder options (e.g. cpol=0,cpha=0)")
	channelMap := fs.String("channel-map", "", "Channel mapping for decode (e.g. clk=0,mosi=1,cs=2)")
	format := fs.String("format", "table", "Output format: json, table, csv")
	outputFile := fs.String("output", "", "Output file")
	fs.Parse(args)

	fmt.Fprintln(os.Stderr, "Note: using mock device (hardware support in Phase 4)")

	// Parse flags
	chList := parseChannels(*channels)
	lblList := parseLabels(*labels)
	sampleRate := parseRate(*rate)
	dur := parseDuration(*duration)

	if len(chList) == 0 {
		chList = []int{0}
	}

	// Build channel configs
	chConfigs := make([]analyzer.ChannelConfig, len(chList))
	for i, ch := range chList {
		label := fmt.Sprintf("CH%d", ch)
		if i < len(lblList) {
			label = lblList[i]
		}
		chConfigs[i] = analyzer.ChannelConfig{Index: ch, Label: label}
	}

	numChannels := 0
	for _, ch := range chList {
		if ch+1 > numChannels {
			numChannels = ch + 1
		}
	}
	if numChannels < 1 {
		numChannels = 1
	}

	a, err := analyzer.OpenMock(analyzer.MockConfig{
		NumChannels: numChannels,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		fatal("open device: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(analyzer.CaptureConfig{
		Channels:   chConfigs,
		SampleRate: sampleRate,
		Duration:   dur,
	})
	if err != nil {
		fatal("capture: %v", err)
	}

	// Build CaptureResult
	captureResult := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:           "cap_cli",
			Device:       "Mock",
			SampleRateHz: result.Buffer.SampleRate,
			SampleCount:  result.Buffer.NumSamples,
			DurationNs:   result.Buffer.NumSamples * 1_000_000_000 / result.Buffer.SampleRate,
		},
		Statistics: schema.Statistics{},
	}

	// Decode if requested
	if *decodeProto != "" {
		reg := native.NewRegistry()
		pipeline := decoder.NewPipeline(reg.All())

		chMap := parseChannelMap(*channelMap)
		opts := parseKeyValuePairs(*decodeOpt)

		results, err := pipeline.Decode(result.Buffer, []decoder.DecodeRequest{
			{DecoderID: *decodeProto, Channels: chMap, Options: opts},
		})
		if err != nil {
			fatal("decode: %v", err)
		}
		captureResult.Protocols = results
		for _, p := range results {
			captureResult.Statistics.TotalFrames += p.FrameCount
		}
	}

	// Output
	w := os.Stdout
	if *outputFile != "" {
		f, err := os.Create(*outputFile)
		if err != nil {
			fatal("create output: %v", err)
		}
		defer f.Close()
		w = f
	}

	switch *format {
	case "json":
		output.FormatJSON(w, captureResult)
	case "csv":
		output.FormatCSV(w, captureResult)
	default:
		output.FormatTable(w, captureResult)
	}
}
