package native

import "testing"

func TestRegistryHasAllNativeDecoders(t *testing.T) {
	reg := NewRegistry()
	decoders := reg.List()
	if len(decoders) < 5 {
		t.Fatalf("expected at least 5 decoders, got %d", len(decoders))
	}
	for _, id := range []string{"uart", "spi", "i2c", "can", "1wire"} {
		dec, ok := reg.Get(id)
		if !ok {
			t.Errorf("decoder %q not found", id)
			continue
		}
		if dec.ID() != id {
			t.Errorf("decoder ID: got %q, want %q", dec.ID(), id)
		}
	}
}

func TestRegistryGetUnknown(t *testing.T) {
	reg := NewRegistry()
	_, ok := reg.Get("nonexistent")
	if ok {
		t.Error("expected false for unknown decoder")
	}
}
