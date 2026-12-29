package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const (
	maxPointerBytes = 1024
	maxPointerDepth = 32
	maxFilterData   = 8 << 20
)

type dataPredicate struct {
	mode, op string
	path     []string
	value    any
}

func (p *filterParser) dataComparison(mode string) (*DisplayFilter, error) {
	if p.take() != "(" {
		return nil, fmt.Errorf("%s needs a quoted JSON pointer in parentheses", mode)
	}
	var pointer string
	if token := p.take(); !strings.HasPrefix(token, `"`) || json.Unmarshal([]byte(token), &pointer) != nil {
		return nil, errors.New("expected a double-quoted JSON pointer")
	}
	if p.take() != ")" {
		return nil, errors.New("expected closing pointer parenthesis")
	}
	path, err := parsePointer(pointer)
	if err != nil {
		return nil, err
	}
	d := &dataPredicate{mode: mode, path: path}
	if mode == "exists" || mode == "missing" {
		return &DisplayFilter{data: d}, nil
	}
	d.op = p.take()
	switch d.op {
	case "==", "!=", "<", "<=", ">", ">=", "contains":
	default:
		return nil, errors.New("expected a typed field comparison")
	}
	token := p.take()
	if !json.Valid([]byte(token)) {
		return nil, errors.New("expected a JSON scalar")
	}
	decoder := json.NewDecoder(strings.NewReader(token))
	decoder.UseNumber()
	if err := decoder.Decode(&d.value); err != nil {
		return nil, errors.New("expected a JSON scalar")
	}
	switch value := d.value.(type) {
	case nil, bool:
		if d.op != "==" && d.op != "!=" && d.op != "contains" {
			return nil, errors.New("null and boolean values do not support ordering")
		}
	case string:
		if d.op != "==" && d.op != "!=" && d.op != "contains" {
			return nil, errors.New("strings do not support ordering")
		}
	case json.Number:
		if _, ok := boundedNumber(value); !ok {
			return nil, errors.New("number exceeds the filter precision limit")
		}
		if mode == "length" {
			if _, err := strconv.ParseUint(string(value), 10, 32); err != nil || d.op == "contains" {
				return nil, errors.New("length needs an unsigned integer comparison")
			}
		}
	default:
		return nil, errors.New("expected a JSON scalar")
	}
	if mode == "length" {
		if _, ok := d.value.(json.Number); !ok {
			return nil, errors.New("length needs an unsigned integer comparison")
		}
	}
	return &DisplayFilter{data: d}, nil
}

func parsePointer(pointer string) ([]string, error) {
	if len(pointer) > maxPointerBytes || pointer != "" && !strings.HasPrefix(pointer, "/") {
		return nil, errors.New("expected a JSON pointer up to 1024 bytes")
	}
	if pointer == "" {
		return nil, nil
	}
	parts := strings.Split(pointer[1:], "/")
	if len(parts) > maxPointerDepth {
		return nil, errors.New("JSON pointer exceeds 32 segments")
	}
	for i, part := range parts {
		for j := 0; j < len(part); j++ {
			if part[j] == '~' {
				j++
				if j == len(part) || part[j] != '0' && part[j] != '1' {
					return nil, errors.New("invalid JSON pointer escape")
				}
			}
		}
		parts[i] = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
	}
	return parts, nil
}

func decodeDisplayData(raw []byte) (any, bool) {
	if len(raw) == 0 || len(raw) > maxFilterData || !json.Valid(raw) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err == nil
}

func pointerValue(value any, path []string) (any, bool) {
	for _, part := range path {
		switch container := value.(type) {
		case map[string]any:
			var ok bool
			value, ok = container[part]
			if !ok {
				return nil, false
			}
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(container) || strconv.Itoa(index) != part {
				return nil, false
			}
			value = container[index]
		default:
			return nil, false
		}
	}
	return value, true
}

// Bound decimal conversion before allocating arbitrary-precision integers.
func boundedNumber(n json.Number) (*big.Rat, bool) {
	s := string(n)
	if len(s) > 128 {
		return nil, false
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exponent, err := strconv.Atoi(s[i+1:])
		if err != nil || exponent < -1024 || exponent > 1024 {
			return nil, false
		}
	}
	return new(big.Rat).SetString(s)
}

func (d *dataPredicate) matches(root any) bool {
	value, found := pointerValue(root, d.path)
	if d.mode == "exists" {
		return found
	}
	if d.mode == "missing" {
		return !found
	}
	if !found {
		return false
	}
	if d.mode == "length" {
		array, ok := value.([]any)
		if !ok {
			return false
		}
		value = json.Number(strconv.Itoa(len(array)))
	}
	if d.op == "contains" {
		if array, ok := value.([]any); ok {
			for _, item := range array {
				if scalarCompare(item, d.value, "==") {
					return true
				}
			}
			return false
		}
		text, ok := value.(string)
		needle, isString := d.value.(string)
		return ok && isString && strings.Contains(text, needle)
	}
	return scalarCompare(value, d.value, d.op)
}

func scalarCompare(value, literal any, op string) bool {
	if literal == nil {
		return (value == nil) == (op == "==")
	}
	var comparison int
	switch expected := literal.(type) {
	case string:
		actual, ok := value.(string)
		if !ok {
			return false
		}
		comparison = strings.Compare(actual, expected)
	case bool:
		actual, ok := value.(bool)
		if !ok {
			return false
		}
		if actual != expected {
			comparison = 1
		}
	case json.Number:
		actual, ok := value.(json.Number)
		if !ok {
			return false
		}
		left, ok := boundedNumber(actual)
		if !ok {
			return false
		}
		right, ok := boundedNumber(expected)
		if !ok {
			return false
		}
		comparison = left.Cmp(right)
	default:
		return false
	}
	switch op {
	case "==":
		return comparison == 0
	case "!=":
		return comparison != 0
	case "<":
		return comparison < 0
	case "<=":
		return comparison <= 0
	case ">":
		return comparison > 0
	case ">=":
		return comparison >= 0
	}
	return false
}
