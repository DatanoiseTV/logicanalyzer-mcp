// Package js provides a JavaScript decoder runtime using the goja pure-Go
// ECMAScript engine. JS decoders are self-contained scripts that export a
// single object describing the protocol and providing decode / detectApplicability
// functions. See the package-level example for the expected script shape.
package js

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
	"github.com/dop251/goja"
)

// JSDecoder wraps a parsed JS decoder script and implements decoder.Decoder.
type JSDecoder struct {
	id               string
	info             decoder.DecoderInfo
	source           string // preserved so each Decode call gets a fresh VM
}

// LoadDecoder parses source as a parenthesised JS object expression and
// extracts decoder metadata. The script must evaluate to an object with at
// least id (string), decode (function), and detectApplicability (function)
// fields.
func LoadDecoder(id, source string) (*JSDecoder, error) {
	vm := goja.New()

	val, err := vm.RunString(source)
	if err != nil {
		return nil, fmt.Errorf("js syntax error: %w", err)
	}

	obj := val.ToObject(vm)
	if obj == nil {
		return nil, fmt.Errorf("decoder script must evaluate to an object")
	}

	// --- required: decode function ---
	decodeFnVal := obj.Get("decode")
	if decodeFnVal == nil || goja.IsUndefined(decodeFnVal) || goja.IsNull(decodeFnVal) {
		return nil, fmt.Errorf("decoder object is missing required 'decode' function")
	}
	if _, ok := goja.AssertFunction(decodeFnVal); !ok {
		return nil, fmt.Errorf("decoder 'decode' field is not a function")
	}

	// --- required: detectApplicability function ---
	detectFnVal := obj.Get("detectApplicability")
	if detectFnVal == nil || goja.IsUndefined(detectFnVal) || goja.IsNull(detectFnVal) {
		return nil, fmt.Errorf("decoder object is missing required 'detectApplicability' function")
	}
	if _, ok := goja.AssertFunction(detectFnVal); !ok {
		return nil, fmt.Errorf("decoder 'detectApplicability' field is not a function")
	}

	// --- id ---
	scriptID := stringField(vm, obj, "id")
	if scriptID == "" {
		scriptID = id
	}

	// --- name / description ---
	name := stringField(vm, obj, "name")
	desc := stringField(vm, obj, "description")

	// --- requiredChannels ---
	var requiredChannels []decoder.ChannelRole
	if rcVal := obj.Get("requiredChannels"); rcVal != nil && !goja.IsUndefined(rcVal) && !goja.IsNull(rcVal) {
		rcArr, ok := rcVal.Export().([]interface{})
		if ok {
			for _, item := range rcArr {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				role := decoder.ChannelRole{}
				if n, ok := m["name"].(string); ok {
					role.Name = n
				}
				if d, ok := m["description"].(string); ok {
					role.Description = d
				}
				requiredChannels = append(requiredChannels, role)
			}
		}
	}

	info := decoder.DecoderInfo{
		ID:               scriptID,
		Name:             name,
		Description:      desc,
		RequiredChannels: requiredChannels,
		Tier:             decoder.TierJS,
	}

	return &JSDecoder{
		id:     scriptID,
		info:   info,
		source: source,
	}, nil
}

// ID returns the decoder's unique identifier.
func (d *JSDecoder) ID() string { return d.id }

// Describe returns metadata about the decoder.
func (d *JSDecoder) Describe() decoder.DecoderInfo { return d.info }

// Decode runs the JS decode function against buf with the provided options.
// A fresh goja runtime is created for each call to keep calls isolated.
func (d *JSDecoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	vm := goja.New()

	val, err := vm.RunString(d.source)
	if err != nil {
		return nil, fmt.Errorf("js eval: %w", err)
	}
	obj := val.ToObject(vm)

	decodeFnVal := obj.Get("decode")
	decodeFn, ok := goja.AssertFunction(decodeFnVal)
	if !ok {
		return nil, fmt.Errorf("decode is not a function")
	}

	channels := opts.Channels
	if channels == nil {
		channels = map[string]int{}
	}
	stream := newStreamAPI(buf, channels)

	streamObj, err := wrapStreamAPI(vm, stream)
	if err != nil {
		return nil, fmt.Errorf("stream wrap: %w", err)
	}

	ret, err := decodeFn(goja.Undefined(), streamObj)
	if err != nil {
		return nil, fmt.Errorf("decode function error: %w", err)
	}

	frames, err := convertFrames(vm, ret)
	if err != nil {
		return nil, fmt.Errorf("frame conversion: %w", err)
	}

	return &decoder.DecodeResult{Frames: frames}, nil
}

// DetectApplicability runs the JS detectApplicability function and returns the
// confidence score (0.0–1.0).
func (d *JSDecoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	vm := goja.New()

	val, err := vm.RunString(d.source)
	if err != nil {
		return 0
	}
	obj := val.ToObject(vm)

	detectFnVal := obj.Get("detectApplicability")
	detectFn, ok := goja.AssertFunction(detectFnVal)
	if !ok {
		return 0
	}

	stream := newStreamAPI(buf, map[string]int{})
	streamObj, err := wrapStreamAPI(vm, stream)
	if err != nil {
		return 0
	}

	ret, err := detectFn(goja.Undefined(), streamObj)
	if err != nil {
		return 0
	}

	return ret.ToFloat()
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// wrapStreamAPI exposes a *StreamAPI to the JS VM as a plain object whose
// properties mirror the Go method names but in camelCase.
func wrapStreamAPI(vm *goja.Runtime, s *StreamAPI) (goja.Value, error) {
	obj := vm.NewObject()

	// Scalar properties.
	if err := obj.Set("numSamples", s.NumSamples()); err != nil {
		return nil, err
	}
	if err := obj.Set("sampleRate", s.SampleRate()); err != nil {
		return nil, err
	}

	// sample(channel, sampleIndex) → 0 or 1
	if err := obj.Set("sample", func(call goja.FunctionCall) goja.Value {
		ch := call.Argument(0).String()
		idx := call.Argument(1).ToInteger()
		return vm.ToValue(s.Sample(ch, idx))
	}); err != nil {
		return nil, err
	}

	// risingEdges(channel) → [{timestamp, sampleIndex}, ...]
	if err := obj.Set("risingEdges", func(call goja.FunctionCall) goja.Value {
		ch := call.Argument(0).String()
		edges := s.RisingEdges(ch)
		return edgesToJS(vm, edges)
	}); err != nil {
		return nil, err
	}

	// fallingEdges(channel) → [{timestamp, sampleIndex}, ...]
	if err := obj.Set("fallingEdges", func(call goja.FunctionCall) goja.Value {
		ch := call.Argument(0).String()
		edges := s.FallingEdges(ch)
		return edgesToJS(vm, edges)
	}); err != nil {
		return nil, err
	}

	// clockPeriod(channel) → number (nanoseconds)
	if err := obj.Set("clockPeriod", func(call goja.FunctionCall) goja.Value {
		ch := call.Argument(0).String()
		return vm.ToValue(s.ClockPeriod(ch))
	}); err != nil {
		return nil, err
	}

	return obj, nil
}

// edgesToJS converts a slice of EdgeInfo into a goja array value.
func edgesToJS(vm *goja.Runtime, edges []EdgeInfo) goja.Value {
	arr := make([]interface{}, len(edges))
	for i, e := range edges {
		m := map[string]interface{}{
			"timestamp":   e.Timestamp,
			"sampleIndex": e.SampleIndex,
		}
		arr[i] = m
	}
	return vm.ToValue(arr)
}

// convertFrames converts the JS return value of decode() (expected to be an
// array of frame objects) into []schema.Frame.
func convertFrames(vm *goja.Runtime, val goja.Value) ([]schema.Frame, error) {
	if val == nil || goja.IsUndefined(val) || goja.IsNull(val) {
		return nil, nil
	}

	exported := val.Export()
	arr, ok := exported.([]interface{})
	if !ok {
		return nil, fmt.Errorf("decode() must return an array, got %T", exported)
	}

	frames := make([]schema.Frame, 0, len(arr))
	for i, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("frame[%d] is not an object", i)
		}

		f := schema.Frame{
			Index: i,
			Data:  map[string]any{},
		}

		if v, ok := toUint64(m["start"]); ok {
			f.StartNs = v
		}
		if v, ok := toUint64(m["end"]); ok {
			f.EndNs = v
		}
		if ann, ok := m["annotation"].(string); ok {
			f.Annotation = ann
		}
		if data, ok := m["data"].(map[string]interface{}); ok {
			for k, v := range data {
				f.Data[k] = v
			}
		}

		frames = append(frames, f)
	}
	return frames, nil
}

// stringField safely reads a string property from a goja object.
func stringField(vm *goja.Runtime, obj *goja.Object, key string) string {
	v := obj.Get(key)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return ""
	}
	return v.String()
}

// toUint64 coerces a JS numeric value (which goja exports as int64 or float64)
// to uint64.
func toUint64(v interface{}) (uint64, bool) {
	switch n := v.(type) {
	case int64:
		if n >= 0 {
			return uint64(n), true
		}
		return 0, false
	case float64:
		return uint64(n), true
	case uint64:
		return n, true
	case int:
		if n >= 0 {
			return uint64(n), true
		}
		return 0, false
	}
	return 0, false
}
