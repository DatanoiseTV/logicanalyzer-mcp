package analysis

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// SearchFrames filters frames by a simple query expression and returns up to
// limit matches.
//
// Query syntax:
//
//	"field == value"       — equality (string or numeric)
//	"field > N"            — numeric greater-than
//	"field < N"            — numeric less-than
//	"field >= N"           — numeric greater-than-or-equal
//	"field <= N"           — numeric less-than-or-equal
//	"field != value"       — not-equal
//	"expr1 && expr2"       — logical AND of two sub-expressions
//
// Special field names (in addition to keys in Frame.Data):
//
//	duration_ns  — EndNs - StartNs
//	start_ns     — Frame.StartNs
//	end_ns       — Frame.EndNs
//	index        — Frame.Index
//	annotation   — Frame.Annotation
func SearchFrames(frames []schema.Frame, query string, limit int) []schema.Frame {
	expr, err := parseExpr(query)
	if err != nil {
		return nil
	}
	var results []schema.Frame
	for _, f := range frames {
		if limit > 0 && len(results) >= limit {
			break
		}
		if expr.match(f) {
			results = append(results, f)
		}
	}
	return results
}

// --------------------------------------------------------------------------
// expression tree

type expr interface {
	match(f schema.Frame) bool
}

type andExpr struct{ left, right expr }

func (e *andExpr) match(f schema.Frame) bool { return e.left.match(f) && e.right.match(f) }

type cmpExpr struct {
	field string
	op    string // "==", "!=", ">", "<", ">=", "<="
	value string // raw string from query
}

func (e *cmpExpr) match(f schema.Frame) bool {
	actual := fieldValue(f, e.field)
	return evalCmp(actual, e.op, e.value)
}

// --------------------------------------------------------------------------
// parsing

func parseExpr(query string) (expr, error) {
	query = strings.TrimSpace(query)

	// Handle && — split on the first occurrence.
	if idx := strings.Index(query, "&&"); idx >= 0 {
		left, err := parseExpr(query[:idx])
		if err != nil {
			return nil, err
		}
		right, err := parseExpr(query[idx+2:])
		if err != nil {
			return nil, err
		}
		return &andExpr{left, right}, nil
	}

	// Try each two-character operator before the single-character ones so we
	// don't accidentally split ">=" on ">".
	for _, op := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if idx := strings.Index(query, op); idx >= 0 {
			field := strings.TrimSpace(query[:idx])
			value := strings.TrimSpace(query[idx+len(op):])
			if field == "" {
				return nil, fmt.Errorf("empty field name in %q", query)
			}
			return &cmpExpr{field: field, op: op, value: value}, nil
		}
	}
	return nil, fmt.Errorf("cannot parse query: %q", query)
}

// --------------------------------------------------------------------------
// field access

// fieldValue returns the string representation of a named field from a frame.
// It checks special computed fields first, then Frame.Data.
func fieldValue(f schema.Frame, field string) string {
	switch field {
	case "duration_ns":
		if f.EndNs >= f.StartNs {
			return strconv.FormatUint(f.EndNs-f.StartNs, 10)
		}
		return "0"
	case "start_ns":
		return strconv.FormatUint(f.StartNs, 10)
	case "end_ns":
		return strconv.FormatUint(f.EndNs, 10)
	case "index":
		return strconv.Itoa(f.Index)
	case "annotation":
		return f.Annotation
	}
	if f.Data != nil {
		if v, ok := f.Data[field]; ok {
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

// --------------------------------------------------------------------------
// comparison evaluation

// evalCmp compares an actual string value against a query value using op.
// It tries numeric comparison first; if either side cannot be parsed as a
// number it falls back to string comparison (only for == and !=).
func evalCmp(actual, op, queryVal string) bool {
	// Normalise hex notation so "0x9F" == "0x9f" etc.
	aLower := strings.ToLower(actual)
	qLower := strings.ToLower(queryVal)

	// Try numeric path.
	aNum, aErr := parseNumber(aLower)
	qNum, qErr := parseNumber(qLower)

	if aErr == nil && qErr == nil {
		switch op {
		case "==":
			return aNum == qNum
		case "!=":
			return aNum != qNum
		case ">":
			return aNum > qNum
		case "<":
			return aNum < qNum
		case ">=":
			return aNum >= qNum
		case "<=":
			return aNum <= qNum
		}
	}

	// String fallback (only equality operators make sense here).
	switch op {
	case "==":
		return aLower == qLower
	case "!=":
		return aLower != qLower
	}
	return false
}

// parseNumber parses decimal or "0x…" hex strings to float64.
func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") {
		n, err := strconv.ParseInt(s[2:], 16, 64)
		return float64(n), err
	}
	return strconv.ParseFloat(s, 64)
}
