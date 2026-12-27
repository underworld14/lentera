// Package practice is the practice engine: the problem bank from the Exercism
// problem specifications, Elo ratings per concept and the FSRS review queue.
package practice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Kind is the type of one parameter or of the result of a problem function.
type Kind string

const (
	Int        Kind = "int"
	Float      Kind = "float"
	String     Kind = "string"
	Bool       Kind = "bool"
	IntList    Kind = "int[]"
	FloatList  Kind = "float[]"
	StringList Kind = "string[]"
	BoolList   Kind = "bool[]"
)

func (k Kind) List() bool { return strings.HasSuffix(string(k), "[]") }

// Elem is the kind of the items of a list kind.
func (k Kind) Elem() Kind { return Kind(strings.TrimSuffix(string(k), "[]")) }

// Param is one input of the function.
type Param struct {
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
}

// Case is one test case. Args and Expected keep the JSON text of the
// canonical data, so big and float numbers do not change.
type Case struct {
	Description string            `json:"description"`
	Args        []json.RawMessage `json:"args"`
	Expected    json.RawMessage   `json:"expected"`
}

// Spec is the shape of one problem that the generators can make tests for:
// one function, inputs and a result of simple kinds.
type Spec struct {
	Slug     string  `json:"slug"`
	Property string  `json:"property"`
	Params   []Param `json:"params"`
	Result   Kind    `json:"result"`
	Cases    []Case  `json:"cases"`
	// Dropped counts the cases that expect an error. Error values differ
	// in each language, so the generated tests leave them out.
	Dropped int `json:"dropped"`
	// BigInts tells that an integer does not fit in a JavaScript number.
	BigInts bool `json:"bigInts"`
}

// ErrShape tells that the generators cannot make tests for the problem.
var ErrShape = errors.New("practice: the canonical data shape is not supported")

type rawCase struct {
	UUID         string          `json:"uuid"`
	Reimplements string          `json:"reimplements"`
	Description  string          `json:"description"`
	Property     string          `json:"property"`
	Input        json.RawMessage `json:"input"`
	Expected     json.RawMessage `json:"expected"`
	Cases        []rawCase       `json:"cases"`
}

// ParseCanonical reads a canonical-data.json file. The problem must have one
// property, the same input keys in each case, and inputs and a result of
// the kinds in Kind. Cases that expect an error and cases that a later
// case reimplements are left out.
func ParseCanonical(slug string, data []byte) (Spec, error) {
	var doc struct {
		Cases []rawCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Spec{}, err
	}
	var flat []rawCase
	var walk func([]rawCase, string)
	walk = func(cs []rawCase, prefix string) {
		for _, c := range cs {
			if len(c.Cases) > 0 {
				walk(c.Cases, joinDescription(prefix, c.Description))
				continue
			}
			c.Description = joinDescription(prefix, c.Description)
			flat = append(flat, c)
		}
	}
	walk(doc.Cases, "")

	replaced := map[string]bool{}
	for _, c := range flat {
		if c.Reimplements != "" {
			replaced[c.Reimplements] = true
		}
	}
	spec := Spec{Slug: slug}
	var keys []string
	var argKinds []Kind
	var result Kind
	for _, c := range flat {
		if replaced[c.UUID] {
			continue
		}
		if isError(c.Expected) {
			spec.Dropped++
			continue
		}
		if spec.Property == "" {
			spec.Property = c.Property
		} else if c.Property != spec.Property {
			return Spec{}, fmt.Errorf("%w: more than one property", ErrShape)
		}
		names, values, err := orderedObject(c.Input)
		if err != nil {
			return Spec{}, fmt.Errorf("%w: %v", ErrShape, err)
		}
		if keys == nil {
			keys = names
			argKinds = make([]Kind, len(names))
		} else if strings.Join(keys, ",") != strings.Join(names, ",") {
			return Spec{}, fmt.Errorf("%w: input keys differ", ErrShape)
		}
		for i, v := range values {
			k, big, err := kindOf(v)
			if err != nil {
				return Spec{}, err
			}
			spec.BigInts = spec.BigInts || big
			if argKinds[i], err = merge(argKinds[i], k); err != nil {
				return Spec{}, err
			}
		}
		k, big, err := kindOf(c.Expected)
		if err != nil {
			return Spec{}, err
		}
		spec.BigInts = spec.BigInts || big
		if result, err = merge(result, k); err != nil {
			return Spec{}, err
		}
		spec.Cases = append(spec.Cases, Case{Description: c.Description, Args: values, Expected: c.Expected})
	}
	if len(spec.Cases) == 0 {
		return Spec{}, fmt.Errorf("%w: no case without an error", ErrShape)
	}
	for i, name := range keys {
		spec.Params = append(spec.Params, Param{Name: name, Kind: settle(argKinds[i])})
	}
	spec.Result = settle(result)
	return spec, nil
}

func joinDescription(prefix, d string) string {
	if prefix == "" {
		return d
	}
	return prefix + " → " + d
}

func isError(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false
	}
	_, ok := obj["error"]
	return ok
}

// orderedObject reads the keys of a JSON object in their order. The order
// gives the order of the function parameters.
func orderedObject(raw json.RawMessage) ([]string, []json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.New("input is not an object")
	}
	var names []string
	var values []json.RawMessage
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		names = append(names, t.(string))
		values = append(values, v)
	}
	return names, values, nil
}

// unknownList is the kind of an empty list before another case shows the
// kind of its items.
const unknownList Kind = "?[]"

// maxSafeInt is the biggest integer that a JavaScript number keeps exactly.
const maxSafeInt = 1<<53 - 1

func kindOf(raw json.RawMessage) (Kind, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", false, err
	}
	switch x := v.(type) {
	case string:
		return String, false, nil
	case bool:
		return Bool, false, nil
	case json.Number:
		return numberKind(x)
	case []any:
		item := Kind("")
		big := false
		for _, e := range x {
			b, _ := json.Marshal(e)
			k, isBig, err := kindOf(b)
			if err != nil {
				return "", false, err
			}
			if k.List() {
				return "", false, fmt.Errorf("%w: nested list", ErrShape)
			}
			big = big || isBig
			if item, err = merge(item, k); err != nil {
				return "", false, err
			}
		}
		if item == "" {
			return unknownList, false, nil
		}
		return item + "[]", big, nil
	case nil:
		return "", false, fmt.Errorf("%w: null value", ErrShape)
	}
	return "", false, fmt.Errorf("%w: object value", ErrShape)
}

func numberKind(n json.Number) (Kind, bool, error) {
	if i, err := n.Int64(); err == nil {
		return Int, i > maxSafeInt || i < -maxSafeInt, nil
	}
	if strings.ContainsAny(n.String(), ".eE") {
		if f, err := n.Float64(); err == nil && !math.IsInf(f, 0) {
			return Float, false, nil
		}
	}
	return "", false, fmt.Errorf("%w: integer %s is too big", ErrShape, n)
}

// merge joins the kinds of the same value in two cases. An int and a float
// make a float.
func merge(a, b Kind) (Kind, error) {
	switch {
	case a == "" || a == b:
		return b, nil
	case b == "":
		return a, nil
	case a == unknownList && b.List():
		return b, nil
	case b == unknownList && a.List():
		return a, nil
	case numeric(a) && numeric(b):
		if a.List() {
			return FloatList, nil
		}
		return Float, nil
	}
	return "", fmt.Errorf("%w: %s and %s in one place", ErrShape, a, b)
}

func numeric(k Kind) bool {
	k = k.Elem()
	return k == Int || k == Float
}

func settle(k Kind) Kind {
	if k == unknownList {
		return IntList
	}
	return k
}
