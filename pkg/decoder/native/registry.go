package native

import (
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/can"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/i2c"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/onewire"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/spi"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/uart"
)

// Registry holds a collection of named decoders.
type Registry struct {
	decoders map[string]decoder.Decoder
}

// NewRegistry creates a Registry pre-loaded with all native decoders.
func NewRegistry() *Registry {
	r := &Registry{decoders: make(map[string]decoder.Decoder)}
	r.Register(uart.New())
	r.Register(spi.New())
	r.Register(i2c.New())
	r.Register(can.New())
	r.Register(onewire.New())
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
