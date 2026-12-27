package practice

import (
	_ "embed"
	"encoding/json"
)

// Info is the concepts and the start rating of one bank problem.
type Info struct {
	Concepts []string `json:"concepts"`
	Rating   float64  `json:"rating"`
}

// DefaultInfo is the info of a problem that problems.json does not list.
var DefaultInfo = Info{Concepts: []string{"basics"}, Rating: 1200}

//go:embed problems.json
var problemsJSON []byte

var problemInfo = func() map[string]Info {
	var m map[string]Info
	if err := json.Unmarshal(problemsJSON, &m); err != nil {
		panic("practice: problems.json: " + err.Error())
	}
	return m
}()

// ProblemInfo returns the concepts and the start rating of a problem from
// problems.json. A problem that is not in the file gets DefaultInfo.
func ProblemInfo(slug string) Info {
	info, ok := problemInfo[slug]
	if !ok {
		return DefaultInfo
	}
	if len(info.Concepts) == 0 {
		info.Concepts = DefaultInfo.Concepts
	}
	if info.Rating == 0 {
		info.Rating = DefaultInfo.Rating
	}
	return info
}
