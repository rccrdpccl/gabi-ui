package main

import (
	"strconv"
	"strings"

	"github.com/lib/pq/oid"
)

// colKind is a PostgreSQL type we can safely recover from Gabi's string-only
// result grid. pgAdmin 7+ compares catalog OIDs and similar fields as ints
// (e.g. did <= 16383); if those columns stay text, the UI raises:
// TypeError: '<=' not supported between instances of 'str' and 'int'.
type colKind int

const (
	kindText colKind = iota
	kindInt4
	kindBool
)

func (k colKind) oid() oid.Oid {
	switch k {
	case kindInt4:
		return oid.T_int4
	case kindBool:
		return oid.T_bool
	default:
		return oid.T_text
	}
}

func (k colKind) width() int16 {
	switch k {
	case kindInt4:
		return 4
	case kindBool:
		return 1
	default:
		return 256
	}
}

func inferColumnKinds(headers []string, data Results) []colKind {
	kinds := make([]colKind, len(headers))
	for col := range headers {
		values := make([]string, 0, len(data))
		for _, row := range data {
			if col < len(row) {
				values = append(values, row[col])
			}
		}
		kinds[col] = inferColumnKind(values)
	}
	return kinds
}

func inferColumnKind(values []string) colKind {
	kind := kindText
	seen := false
	for _, v := range values {
		if v == "" {
			continue
		}
		next := classifyValue(v)
		if !seen {
			kind = next
			seen = true
			continue
		}
		if next != kind {
			return kindText
		}
	}
	if !seen {
		return kindText
	}
	return kind
}

func classifyValue(v string) colKind {
	if isBoolLiteral(v) {
		return kindBool
	}
	if isInt4(v) {
		return kindInt4
	}
	return kindText
}

func isBoolLiteral(v string) bool {
	switch strings.ToLower(v) {
	case "t", "f", "true", "false":
		return true
	default:
		return false
	}
}

func isInt4(v string) bool {
	_, err := strconv.ParseInt(v, 10, 32)
	return err == nil
}

func convertRow(values []string, kinds []colKind) []any {
	row := make([]any, len(kinds))
	for i, kind := range kinds {
		v := ""
		if i < len(values) {
			v = values[i]
		}
		row[i] = convertValue(kind, v)
	}
	return row
}

func convertValue(kind colKind, v string) any {
	if v == "" && kind != kindText {
		return nil
	}
	switch kind {
	case kindInt4:
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return nil
		}
		return int32(n)
	case kindBool:
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil
		}
		return b
	default:
		return v
	}
}
