// Package spiflash implements a stacked decoder that interprets SPI frames as
// SPI Flash (JEDEC) commands. It recognises common JEDEC commands:
//
//	0x9F  Read JEDEC ID
//	0x03  Read Data
//	0x02  Page Program
//	0x06  Write Enable
//	0x04  Write Disable
//	0x05  Read Status Register
//	0x20  Sector Erase
package spiflash

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// jedecCommands maps command byte values to human-readable names.
var jedecCommands = map[uint8]string{
	0x9F: "Read JEDEC ID",
	0x03: "Read Data",
	0x02: "Page Program",
	0x06: "Write Enable",
	0x04: "Write Disable",
	0x05: "Read Status Register",
	0x20: "Sector Erase",
}

// Decoder implements decoder.FrameDecoder for SPI Flash commands.
type Decoder struct{}

// New returns a new SPI Flash Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "spi_flash"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:               "spi_flash",
		Name:             "SPI Flash (JEDEC)",
		Description:      "Interprets SPI frames as SPI Flash JEDEC commands",
		RequiredChannels: []decoder.ChannelRole{},
		Tier:             decoder.TierNative,
	}
}

// parseByteValue parses a hex string like "0x9F" or a decimal string into a uint8.
func parseByteValue(v any) (uint8, bool) {
	switch val := v.(type) {
	case uint8:
		return val, true
	case int:
		return uint8(val), true
	case float64:
		return uint8(val), true
	case string:
		s := strings.TrimSpace(val)
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			n, err := strconv.ParseUint(s[2:], 16, 8)
			if err != nil {
				return 0, false
			}
			return uint8(n), true
		}
		n, err := strconv.ParseUint(s, 10, 8)
		if err != nil {
			return 0, false
		}
		return uint8(n), true
	}
	return 0, false
}

// DecodeFrames interprets a slice of SPI frames as SPI Flash transactions.
// Each transaction starts with a command byte (the first MOSI byte in each
// group), followed by optional address and data bytes.
// For simplicity every call to DecodeFrames treats the entire input as a
// single transaction (CS grouping would happen at the SPI layer).
func (d *Decoder) DecodeFrames(frames []schema.Frame, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if len(frames) == 0 {
		return &decoder.DecodeResult{}, nil
	}

	result := &decoder.DecodeResult{}

	// Group frames into transactions. We treat contiguous frames as one
	// transaction (real CS grouping is handled upstream by the SPI decoder).
	// A new transaction begins whenever frame indices are non-contiguous or
	// at the very start.
	type transaction struct {
		frames []schema.Frame
	}

	var transactions []transaction
	var current []schema.Frame

	for i, f := range frames {
		if i == 0 || f.Index != frames[i-1].Index+1 {
			if len(current) > 0 {
				transactions = append(transactions, transaction{frames: current})
			}
			current = []schema.Frame{f}
		} else {
			current = append(current, f)
		}
	}
	if len(current) > 0 {
		transactions = append(transactions, transaction{frames: current})
	}

	frameIndex := 0
	for _, txn := range transactions {
		if len(txn.frames) == 0 {
			continue
		}

		// First frame is the command byte.
		cmdFrame := txn.frames[0]
		mosiVal, ok := cmdFrame.Data["mosi"]
		if !ok {
			continue
		}

		cmdByte, ok := parseByteValue(mosiVal)
		if !ok {
			continue
		}

		cmdName, known := jedecCommands[cmdByte]
		if !known {
			cmdName = fmt.Sprintf("Unknown (0x%02X)", cmdByte)
		}

		// Collect payload bytes (remaining frames in transaction).
		var payloadBytes []string
		for _, pf := range txn.frames[1:] {
			if mv, ok := pf.Data["mosi"]; ok {
				payloadBytes = append(payloadBytes, fmt.Sprintf("%v", mv))
			}
		}

		data := map[string]any{
			"command":      cmdName,
			"command_byte": fmt.Sprintf("0x%02X", cmdByte),
			"payload_len":  len(payloadBytes),
		}
		if len(payloadBytes) > 0 {
			data["payload"] = payloadBytes
		}

		annotation := fmt.Sprintf("%s [%d bytes]", cmdName, len(payloadBytes))

		outFrame := schema.Frame{
			Index:      frameIndex,
			StartNs:    cmdFrame.StartNs,
			EndNs:      txn.frames[len(txn.frames)-1].EndNs,
			Data:       data,
			Annotation: annotation,
		}
		result.Frames = append(result.Frames, outFrame)
		frameIndex++
	}

	return result, nil
}
