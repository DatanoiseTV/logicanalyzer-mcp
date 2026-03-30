package spiflash_test

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/spiflash"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestSPIFlashDecodeJEDEC(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x9F"}, Annotation: "MOSI: 0x9F"},
		{Index: 1, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
		{Index: 2, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
		{Index: 3, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
	}

	dec := spiflash.New()
	result, err := dec.DecodeFrames(frames, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatal("no frames")
	}
	if result.Frames[0].Data["command"] != "Read JEDEC ID" {
		t.Errorf("command: got %v", result.Frames[0].Data["command"])
	}
}

func TestSPIFlashDecodeWriteEnable(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x06"}, Annotation: "MOSI: 0x06"},
	}

	dec := spiflash.New()
	result, err := dec.DecodeFrames(frames, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatal("no frames")
	}
	if result.Frames[0].Data["command"] != "Write Enable" {
		t.Errorf("command: got %v", result.Frames[0].Data["command"])
	}
	if result.Frames[0].Data["payload_len"] != 0 {
		t.Errorf("payload_len: got %v, want 0", result.Frames[0].Data["payload_len"])
	}
}

func TestSPIFlashDecodeReadData(t *testing.T) {
	// Read Data: 0x03 + 3 address bytes
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x03"}, Annotation: "MOSI: 0x03"},
		{Index: 1, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
		{Index: 2, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
		{Index: 3, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
	}

	dec := spiflash.New()
	result, err := dec.DecodeFrames(frames, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatal("no frames")
	}
	if result.Frames[0].Data["command"] != "Read Data" {
		t.Errorf("command: got %v", result.Frames[0].Data["command"])
	}
	if result.Frames[0].Data["payload_len"] != 3 {
		t.Errorf("payload_len: got %v, want 3", result.Frames[0].Data["payload_len"])
	}
}

func TestSPIFlashDecodeUnknownCommand(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0xFF"}, Annotation: "MOSI: 0xFF"},
	}

	dec := spiflash.New()
	result, err := dec.DecodeFrames(frames, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatal("no frames")
	}
	cmd := result.Frames[0].Data["command"].(string)
	if cmd != "Unknown (0xFF)" {
		t.Errorf("unexpected command name: %v", cmd)
	}
}

func TestSPIFlashDecodeMultipleTransactions(t *testing.T) {
	// Two separate transactions (non-contiguous indices).
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x06"}, Annotation: "MOSI: 0x06"},
		// gap — new transaction
		{Index: 5, Data: map[string]any{"mosi": "0x9F"}, Annotation: "MOSI: 0x9F"},
		{Index: 6, Data: map[string]any{"mosi": "0x00"}, Annotation: "MOSI: 0x00"},
	}

	dec := spiflash.New()
	result, err := dec.DecodeFrames(frames, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(result.Frames))
	}
	if result.Frames[0].Data["command"] != "Write Enable" {
		t.Errorf("txn 0 command: got %v", result.Frames[0].Data["command"])
	}
	if result.Frames[1].Data["command"] != "Read JEDEC ID" {
		t.Errorf("txn 1 command: got %v", result.Frames[1].Data["command"])
	}
}

func TestSPIFlashID(t *testing.T) {
	dec := spiflash.New()
	if dec.ID() != "spi_flash" {
		t.Errorf("ID: got %q, want spi_flash", dec.ID())
	}
}

func TestSPIFlashDescribe(t *testing.T) {
	dec := spiflash.New()
	info := dec.Describe()
	if info.ID != "spi_flash" {
		t.Errorf("Describe ID: got %q", info.ID)
	}
}

func TestSPIFlashDecodeEmpty(t *testing.T) {
	dec := spiflash.New()
	result, err := dec.DecodeFrames(nil, decoder.DecoderOptions{})
	if err != nil {
		t.Fatalf("decode empty: %v", err)
	}
	if len(result.Frames) != 0 {
		t.Errorf("expected no frames, got %d", len(result.Frames))
	}
}
