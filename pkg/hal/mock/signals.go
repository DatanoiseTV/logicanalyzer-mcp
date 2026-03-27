package mock

import "github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"

// SignalGenerator produces synthetic waveforms into a SampleBuffer.
type SignalGenerator interface {
	Fill(buf *hal.SampleBuffer, channelOffset int)
}

// setBit sets the value (0 or 1) of a channel at a given sample index in buf.
func setBit(buf *hal.SampleBuffer, channel int, sampleIdx uint64, value byte) {
	if channel >= buf.NumChannels || sampleIdx >= buf.NumSamples {
		return
	}
	bytesPerSample := (buf.NumChannels + 7) / 8
	byteOffset := uint64(bytesPerSample)*sampleIdx + uint64(channel/8)
	bitOffset := uint(channel % 8)
	if byteOffset >= uint64(len(buf.Data)) {
		return
	}
	if value == 1 {
		buf.Data[byteOffset] |= 1 << bitOffset
	} else {
		buf.Data[byteOffset] &^= 1 << bitOffset
	}
}

// --- Clock Signal ---

type clockSignal struct {
	frequencyHz uint64
}

// ClockSignal returns a SignalGenerator that produces a square wave at the
// given frequency. The first half-period is high, the second is low.
func ClockSignal(frequencyHz uint64) SignalGenerator {
	return &clockSignal{frequencyHz: frequencyHz}
}

func (c *clockSignal) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || c.frequencyHz == 0 {
		return
	}
	// Number of samples per full clock period.
	samplesPerPeriod := buf.SampleRate / c.frequencyHz
	if samplesPerPeriod == 0 {
		samplesPerPeriod = 1
	}
	halfPeriod := samplesPerPeriod / 2
	if halfPeriod == 0 {
		halfPeriod = 1
	}

	for i := uint64(0); i < buf.NumSamples; i++ {
		phase := i % samplesPerPeriod
		if phase < halfPeriod {
			setBit(buf, channelOffset, i, 1)
		} else {
			setBit(buf, channelOffset, i, 0)
		}
	}
}

// --- UART Signal ---

type uartSignal struct {
	baudRate uint64
	data     []byte
}

// UARTSignal returns a SignalGenerator that produces an 8N1 UART waveform.
// Idle is high, start bit is low, 8 data bits LSB first, stop bit is high.
// The signal begins with 2 bit-times of idle high before the data.
func UARTSignal(baudRate uint64, data []byte) SignalGenerator {
	return &uartSignal{baudRate: baudRate, data: data}
}

func (u *uartSignal) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || u.baudRate == 0 {
		return
	}
	samplesPerBit := buf.SampleRate / u.baudRate
	if samplesPerBit == 0 {
		samplesPerBit = 1
	}

	// Fill everything with idle high first.
	for i := uint64(0); i < buf.NumSamples; i++ {
		setBit(buf, channelOffset, i, 1)
	}

	// Start after 2 idle bit-times.
	cursor := uint64(2) * samplesPerBit

	for _, b := range u.data {
		// Start bit: low.
		for s := uint64(0); s < samplesPerBit; s++ {
			setBit(buf, channelOffset, cursor+s, 0)
		}
		cursor += samplesPerBit

		// 8 data bits, LSB first.
		for bit := 0; bit < 8; bit++ {
			val := byte((b >> uint(bit)) & 1)
			for s := uint64(0); s < samplesPerBit; s++ {
				setBit(buf, channelOffset, cursor+s, val)
			}
			cursor += samplesPerBit
		}

		// Stop bit: high.
		for s := uint64(0); s < samplesPerBit; s++ {
			setBit(buf, channelOffset, cursor+s, 1)
		}
		cursor += samplesPerBit
	}
	// Remaining samples are already idle high.
}

// --- SPI Signal ---

type spiSignal struct {
	clockHz uint64
	data    []byte
	cpol    byte
	cpha    byte
}

// SPISignal returns a SignalGenerator that produces a 3-channel SPI waveform.
// Channel layout relative to channelOffset:
//   - channelOffset+0: CLK
//   - channelOffset+1: MOSI
//   - channelOffset+2: CS (active low)
//
// Data bits are clocked out MSB first.
// cpol controls the idle clock polarity; cpha controls sampling edge.
func SPISignal(clockHz uint64, data []byte, cpol, cpha byte) SignalGenerator {
	return &spiSignal{clockHz: clockHz, data: data, cpol: cpol, cpha: cpha}
}

func (s *spiSignal) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || s.clockHz == 0 {
		return
	}

	clkCh := channelOffset
	mosiCh := channelOffset + 1
	csCh := channelOffset + 2

	samplesPerHalfClock := buf.SampleRate / (s.clockHz * 2)
	if samplesPerHalfClock == 0 {
		samplesPerHalfClock = 1
	}

	// Idle state: CS high, CLK at cpol, MOSI low.
	for i := uint64(0); i < buf.NumSamples; i++ {
		setBit(buf, clkCh, i, s.cpol)
		setBit(buf, mosiCh, i, 0)
		setBit(buf, csCh, i, 1)
	}

	// Start after one full clock period of idle.
	cursor := samplesPerHalfClock * 2

	if len(s.data) == 0 {
		return
	}

	// Assert CS low.
	csStart := cursor

	// For each byte, clock out 8 bits MSB first.
	// We set MOSI and CLK transitions sample by sample.
	for _, b := range s.data {
		for bit := 7; bit >= 0; bit-- {
			mosiVal := byte((b >> uint(bit)) & 1)

			if s.cpha == 0 {
				// CPHA=0: data is set before the first clock edge (setup before leading edge).
				// Leading edge is the first transition from idle.
				// First half: CLK at cpol, MOSI valid.
				for i := uint64(0); i < samplesPerHalfClock; i++ {
					setBit(buf, clkCh, cursor+i, s.cpol)
					setBit(buf, mosiCh, cursor+i, mosiVal)
					setBit(buf, csCh, cursor+i, 0)
				}
				cursor += samplesPerHalfClock
				// Second half: CLK toggled (active edge), MOSI still valid.
				for i := uint64(0); i < samplesPerHalfClock; i++ {
					setBit(buf, clkCh, cursor+i, 1-s.cpol)
					setBit(buf, mosiCh, cursor+i, mosiVal)
					setBit(buf, csCh, cursor+i, 0)
				}
				cursor += samplesPerHalfClock
			} else {
				// CPHA=1: data changes on the leading edge, sampled on trailing edge.
				// First half: CLK toggles (leading edge), MOSI changes.
				for i := uint64(0); i < samplesPerHalfClock; i++ {
					setBit(buf, clkCh, cursor+i, 1-s.cpol)
					setBit(buf, mosiCh, cursor+i, mosiVal)
					setBit(buf, csCh, cursor+i, 0)
				}
				cursor += samplesPerHalfClock
				// Second half: CLK returns to idle (trailing/sample edge).
				for i := uint64(0); i < samplesPerHalfClock; i++ {
					setBit(buf, clkCh, cursor+i, s.cpol)
					setBit(buf, mosiCh, cursor+i, mosiVal)
					setBit(buf, csCh, cursor+i, 0)
				}
				cursor += samplesPerHalfClock
			}
		}
	}

	// Mark CS start through current cursor as CS low (already done per-sample above).
	// De-assert CS: one idle period after last bit.
	_ = csStart

	// CLK back to idle and CS high for remaining samples already set in initial fill.
	// Reset CLK to cpol for cursor onwards (it may be toggled).
	for i := cursor; i < buf.NumSamples; i++ {
		setBit(buf, clkCh, i, s.cpol)
		setBit(buf, csCh, i, 1)
	}
}
