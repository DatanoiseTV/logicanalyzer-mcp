package js

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestJSDecoderInterface(t *testing.T) {
	source := `({
        id: "test_decoder",
        name: "Test Decoder",
        description: "A test JS decoder",
        requiredChannels: [{name: "data", description: "Data line"}],
        decode: function(stream) {
            return [{start: 0, end: 100, data: {value: "hello"}, annotation: "test frame"}];
        },
        detectApplicability: function(stream) {
            return 0.5;
        }
    })`

	dec, err := LoadDecoder("test", source)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	var _ decoder.Decoder = dec

	if dec.ID() != "test_decoder" {
		t.Errorf("id: got %q", dec.ID())
	}

	info := dec.Describe()
	if info.Name != "Test Decoder" {
		t.Errorf("name: got %q", info.Name)
	}
	if info.Tier != decoder.TierJS {
		t.Errorf("tier: got %q", info.Tier)
	}
}

func TestJSDecoderDecode(t *testing.T) {
	source := `({
        id: "bit_counter",
        name: "Bit Counter",
        description: "Counts rising edges",
        requiredChannels: [{name: "clk", description: "Clock"}],
        decode: function(stream) {
            var edges = stream.risingEdges("clk");
            var frames = [];
            for (var i = 0; i < edges.length; i++) {
                frames.push({
                    start: edges[i].timestamp,
                    end: edges[i].timestamp + 100,
                    data: {edge_index: i},
                    annotation: "Rising edge " + i
                });
            }
            return frames;
        },
        detectApplicability: function(stream) {
            return 0;
        }
    })`

	dec, err := LoadDecoder("bit_counter", source)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Create a clock signal
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  10_000_000,
		NumSamples:  100,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) == 0 {
		t.Fatal("no frames decoded")
	}

	// Should have a frame for each rising edge
	if len(result.Frames) < 5 {
		t.Errorf("expected >= 5 frames (rising edges in 100 samples at 1MHz/10MHz), got %d", len(result.Frames))
	}
}

func TestJSDecoderWithSampling(t *testing.T) {
	// JS decoder that samples data on clock edges — like a basic SPI
	source := `({
        id: "simple_spi",
        name: "Simple SPI",
        description: "Samples data on clock rising edges, 8 bits per frame",
        requiredChannels: [
            {name: "clk", description: "Clock"},
            {name: "data", description: "Data"}
        ],
        decode: function(stream) {
            var edges = stream.risingEdges("clk");
            var frames = [];
            var byte_val = 0;
            var bit_count = 0;
            var frame_start = 0;

            for (var i = 0; i < edges.length; i++) {
                if (bit_count === 0) {
                    frame_start = edges[i].timestamp;
                }
                var bit = stream.sample("data", edges[i].sampleIndex);
                byte_val = (byte_val << 1) | bit;
                bit_count++;

                if (bit_count === 8) {
                    var hex = "0x" + ("0" + byte_val.toString(16).toUpperCase()).slice(-2);
                    frames.push({
                        start: frame_start,
                        end: edges[i].timestamp,
                        data: {value: hex},
                        annotation: hex
                    });
                    byte_val = 0;
                    bit_count = 0;
                }
            }
            return frames;
        },
        detectApplicability: function(stream) {
            return 0;
        }
    })`

	dec, err := LoadDecoder("simple_spi", source)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Create SPI-like signal: clock on ch0, data on ch1
	sampleRate := uint64(10_000_000)
	numSamples := uint64(500)
	dev := mock.New(mock.Config{
		NumChannels: 2,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	// Note: SPISignal writes CLK to ch0, MOSI to ch1, CS to ch2
	// But we only have 2 channels here so CS won't work
	// The decoder just looks at clk+data without CS awareness

	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0, "data": 1},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) == 0 {
		t.Fatal("no frames decoded")
	}
}

func TestJSDecoderDetectApplicability(t *testing.T) {
	source := `({
        id: "always_match",
        name: "Always Match",
        description: "Always returns 0.8 confidence",
        requiredChannels: [],
        decode: function(stream) { return []; },
        detectApplicability: function(stream) {
            if (stream.numSamples > 0) return 0.8;
            return 0;
        }
    })`

	dec, _ := LoadDecoder("always_match", source)

	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  100,
		SampleRate:  1_000_000,
		Data:        make([]byte, 100),
	}

	confidence := dec.DetectApplicability(buf)
	if confidence != 0.8 {
		t.Errorf("confidence: got %f, want 0.8", confidence)
	}
}

func TestLoadInvalidJS(t *testing.T) {
	_, err := LoadDecoder("bad", "this is not valid javascript {{{")
	if err == nil {
		t.Error("expected error for invalid JS")
	}
}

func TestLoadMissingFields(t *testing.T) {
	_, err := LoadDecoder("incomplete", `({id: "test"})`)
	if err == nil {
		t.Error("expected error for missing decode function")
	}
}
