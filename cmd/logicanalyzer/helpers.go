package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(2)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

// parseChannels parses "0,1,2" into []int
func parseChannels(s string) []int {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	channels := make([]int, 0, len(parts))
	for _, p := range parts {
		ch, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			fatal("invalid channel: %q", p)
		}
		channels = append(channels, ch)
	}
	return channels
}

// parseLabels parses "CLK,MOSI,CS" into []string
func parseLabels(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// parseRate parses "10MHz", "1kHz", "115200" into Hz
func parseRate(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "auto" || s == "0" {
		return 0
	}
	multiplier := uint64(1)
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "mhz") {
		multiplier = 1_000_000
		s = strings.TrimSuffix(lower, "mhz")
	} else if strings.HasSuffix(lower, "khz") {
		multiplier = 1_000
		s = strings.TrimSuffix(lower, "khz")
	} else if strings.HasSuffix(lower, "hz") {
		s = strings.TrimSuffix(lower, "hz")
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		fatal("invalid rate: %q", s)
	}
	return uint64(val * float64(multiplier))
}

// parseDuration parses "500ms", "1s", "100us" into time.Duration
func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		fatal("invalid duration: %q", s)
	}
	return d
}

// parseKeyValuePairs parses "key=val,key2=val2" into map[string]any
func parseKeyValuePairs(s string) map[string]any {
	if s == "" {
		return nil
	}
	result := make(map[string]any)
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fatal("invalid key=value: %q", pair)
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// Try int first, then float, then string
		if i, err := strconv.Atoi(val); err == nil {
			result[key] = i
		} else if f, err := strconv.ParseFloat(val, 64); err == nil {
			result[key] = f
		} else {
			result[key] = val
		}
	}
	return result
}

// parseChannelMap parses "clk=0,mosi=1,cs=2" into map[string]int
func parseChannelMap(s string) map[string]int {
	if s == "" {
		return nil
	}
	result := make(map[string]int)
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fatal("invalid channel map: %q", pair)
		}
		ch, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			fatal("invalid channel number: %q", parts[1])
		}
		result[strings.TrimSpace(parts[0])] = ch
	}
	return result
}
