package native

import (
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/can"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/i2c"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/onewire"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/spi"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/spiflash"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/uart"
)

// Registry holds a collection of named decoders and frame decoders.
type Registry struct {
	decoders      map[string]decoder.Decoder
	frameDecoders map[string]decoder.FrameDecoder
}

// NewRegistry creates a Registry pre-loaded with all native decoders.
func NewRegistry() *Registry {
	r := &Registry{
		decoders:      make(map[string]decoder.Decoder),
		frameDecoders: make(map[string]decoder.FrameDecoder),
	}
	r.Register(uart.New())
	r.Register(spi.New())
	r.Register(i2c.New())
	r.Register(can.New())
	r.Register(onewire.New())
	r.RegisterFrameDecoder(spiflash.New())
	return r
}

// Register adds dec to the registry keyed by its ID.
func (r *Registry) Register(dec decoder.Decoder) {
	r.decoders[dec.ID()] = dec
}

// Get returns the decoder with the given id and whether it was found.
func (r *Registry) Get(id string) (decoder.Decoder, bool) {
	dec, ok := r.decoders[id]
	return dec, ok
}

// List returns a slice of all registered decoder IDs.
func (r *Registry) List() []string {
	ids := make([]string, 0, len(r.decoders))
	for id := range r.decoders {
		ids = append(ids, id)
	}
	return ids
}

// All returns a slice of all registered decoders.
func (r *Registry) All() []decoder.Decoder {
	decoders := make([]decoder.Decoder, 0, len(r.decoders))
	for _, dec := range r.decoders {
		decoders = append(decoders, dec)
	}
	return decoders
}

// RegisterFrameDecoder adds a FrameDecoder to the registry.
func (r *Registry) RegisterFrameDecoder(dec decoder.FrameDecoder) {
	r.frameDecoders[dec.ID()] = dec
}

// GetFrameDecoder returns the FrameDecoder with the given id and whether it was found.
func (r *Registry) GetFrameDecoder(id string) (decoder.FrameDecoder, bool) {
	dec, ok := r.frameDecoders[id]
	return dec, ok
}

// AllFrameDecoders returns a slice of all registered frame decoders.
func (r *Registry) AllFrameDecoders() []decoder.FrameDecoder {
	decoders := make([]decoder.FrameDecoder, 0, len(r.frameDecoders))
	for _, dec := range r.frameDecoders {
		decoders = append(decoders, dec)
	}
	return decoders
}
