package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/itchyny/gojq"

	"lentera/checkspec"
)

// parseJSON reads the JSON values in text. One value is the result. Many
// values, such as the lines of a JSON log, make an array, as jq --slurp does.
func parseJSON(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	var values []any
	for {
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the text is not JSON (%v)", err)
		}
		values = append(values, v)
	}
	switch len(values) {
	case 0:
		return nil, errors.New("there is no JSON in the text")
	case 1:
		return values[0], nil
	}
	return values, nil
}

// runJQ returns all results of a jq query.
func runJQ(query string, input any) ([]any, error) {
	parsed, err := gojq.Parse(query)
	if err != nil {
		return nil, fmt.Errorf("the jq query %q is not valid: %w", query, err)
	}
	code, err := gojq.Compile(parsed)
	if err != nil {
		return nil, fmt.Errorf("the jq query %q is not valid: %w", query, err)
	}
	var results []any
	iter := code.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			return results, nil
		}
		if err, ok := v.(error); ok {
			return results, fmt.Errorf("the jq query %q failed: %w", query, err)
		}
		results = append(results, v)
	}
}

// checkJQ returns the jq conditions that input does not meet. The Nth
// result of a query must meet the Nth assertion of the query.
func checkJQ(checks []checkspec.JQ, input any) []string {
	var problems []string
	for _, c := range checks {
		results, err := runJQ(c.Query, input)
		if err != nil {
			problems = append(problems, capitalize(err.Error())+".")
			continue
		}
		if len(results) < len(c.Assertions) {
			problems = append(problems, fmt.Sprintf("Expected the jq query %q to give %d results, got %d.", c.Query, len(c.Assertions), len(results)))
			continue
		}
		for i, a := range c.Assertions {
			if !meets(a, results[i]) {
				problems = append(problems, fmt.Sprintf("Expected the jq query %q to give %s, got %s.", c.Query, assertionText(a), stringify(results[i])))
			}
		}
	}
	return problems
}

func assertionText(a checkspec.JQAssertion) string {
	if a.Text != "" {
		return a.Text
	}
	return a.Op + " " + stringify(a.Value)
}

func meets(a checkspec.JQAssertion, got any) bool {
	switch a.Type {
	case "bool", "string":
		if a.Op != "==" {
			return false
		}
		switch want := a.Value.(type) {
		case bool:
			have, ok := got.(bool)
			return ok && have == want
		case string:
			have, ok := got.(string)
			return ok && have == want
		}
	case "int":
		have, ok := number(got)
		want, wantOK := number(a.Value)
		if !ok || !wantOK {
			return false
		}
		switch a.Op {
		case "==":
			return have == want
		case ">=":
			return have >= want
		case ">":
			return have > want
		case "<":
			return have < want
		}
	}
	return false
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// checkPath compares the first result of a jq path with the wanted text.
func checkPath(p checkspec.JSONPath, want string, input any) string {
	results, err := runJQ(p.Path, input)
	if err != nil {
		return capitalize(err.Error()) + "."
	}
	if len(results) == 0 {
		return fmt.Sprintf("Expected the body to have a value at %s.", p.Path)
	}
	got := results[0]
	switch p.Op {
	case "eq":
		if stringify(got) != want {
			return fmt.Sprintf("Expected %s to be %q, got %s.", p.Path, want, stringify(got))
		}
	case "contains":
		if !contains(got, want) {
			return fmt.Sprintf("Expected %s to contain %q, got %s.", p.Path, want, stringify(got))
		}
	case "notContains":
		if contains(got, want) {
			return fmt.Sprintf("Expected %s not to contain %q, got %s.", p.Path, want, stringify(got))
		}
	case "gt":
		have, ok := number(got)
		limit, err := strconv.ParseFloat(want, 64)
		if !ok || err != nil || have <= limit {
			return fmt.Sprintf("Expected %s to be more than %s, got %s.", p.Path, want, stringify(got))
		}
	default:
		return fmt.Sprintf("This CLI cannot compare a path with %q. Update the CLI.", p.Op)
	}
	return ""
}

// contains tells if an array has the wanted text as an element, or if the
// text of another value has it.
func contains(got any, want string) bool {
	if list, ok := got.([]any); ok {
		for _, item := range list {
			if stringify(item) == want {
				return true
			}
		}
		return false
	}
	return strings.Contains(stringify(got), want)
}

// stringify makes the text of a JSON value: a string stays as it is.
func stringify(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSpace(b.String())
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
