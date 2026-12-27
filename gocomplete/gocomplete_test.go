package gocomplete_test

import (
	"slices"
	"strings"
	"testing"

	"app/gocomplete"
)

// complete puts the cursor at the ‸ mark of the first file.
func complete(t *testing.T, sources ...string) map[string]gocomplete.Item {
	t.Helper()
	offset := strings.Index(sources[0], "‸")
	if offset < 0 {
		t.Fatal("no cursor in the first file")
	}
	files := []gocomplete.File{{Name: "code.go", Content: strings.Replace(sources[0], "‸", "", 1)}}
	for _, source := range sources[1:] {
		files = append(files, gocomplete.File{Name: "other.go", Content: source})
	}
	items := map[string]gocomplete.Item{}
	found, _ := gocomplete.Complete(files, offset)
	for _, item := range found {
		if _, twice := items[item.Label]; twice {
			t.Errorf("%s is in the list two times", item.Label)
		}
		items[item.Label] = item
	}
	return items
}

const fetch = `package main

import (
	"fmt"
	"io"
	"net/http"
)

func getIssueData(url string) ([]byte, error) {
	res, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %w", err)
	}
	defer res.Body.Close()
	BODY
}
`

func TestCompleteGivesTheNamesThatFitTheCursor(t *testing.T) {
	inFetch := func(line string) string { return strings.Replace(fetch, "BODY", line, 1) }
	laravel := "package main\n\nimport \"go.laravel.com/web\"\n\nfunc show(r *web.Request) *web.Response {\n\treturn web.‸\n}\n"
	tests := []struct {
		name    string
		sources []string
		want    []string
		not     []string
	}{
		{"fields and methods of a value", []string{inFetch("data, err := io.ReadAll(res.‸)")}, []string{"Body", "StatusCode", "Cookies"}, []string{"break", "fmt", "body"}},
		{"a value before a line that is complete", []string{inFetch("res.‸\n\treturn nil, nil")}, []string{"Body"}, nil},
		{"a value in the middle of a word", []string{inFetch("res.Bo‸dy")}, []string{"Body"}, nil},
		{"methods of an embedded interface", []string{inFetch("res.Body.‸")}, []string{"Read", "Close"}, nil},
		{"names of a package", []string{inFetch("http.G‸")}, []string{"Get", "StatusOK", "Client"}, []string{"goto", "body"}},
		{"local names, packages and builtins", []string{inFetch("‸")}, []string{"res", "err", "url", "fmt", "http", "getIssueData", "append", "len", "string", "nil"}, []string{"Body"}},
		{"names of the other files", []string{inFetch("var i Is‸"), "package main\n\ntype Issue struct{ Title string }\n"}, []string{"Issue"}, nil},
		{"private fields of the lesson", []string{"package main\n\ntype user struct{ name string }\n\nfunc f(u *user) { u.‸ }\n"}, []string{"name"}, nil},
		{"private fields of a package stay hidden", []string{"package main\n\nimport \"strings\"\n\nfunc f(b strings.Builder) { b.‸ }\n"}, []string{"WriteString"}, []string{"buf"}},
		{"fields of a struct literal", []string{inFetch("c := http.Client{Ti‸}")}, []string{"Timeout"}, nil},
		{"a name before its declaration", []string{inFetch("‸\n\tlater := 1")}, []string{"res"}, []string{"later"}},
		{"a new name", []string{inFetch("re‸ := 1")}, nil, []string{"res"}},
		{"a string", []string{inFetch(`fmt.Println("res.‸")`)}, nil, []string{"Body", "res"}},
		{"a comment", []string{inFetch("// res.‸")}, nil, []string{"Body", "res"}},
		{"an unknown value", []string{inFetch("nothing.‸")}, nil, []string{"Body", "res"}},
		{"Laravel for Go", []string{laravel}, []string{"JSON", "Fail"}, nil},
		{"Eino", []string{"package main\n\nimport \"github.com/cloudwego/eino/schema\"\n\nvar m = schema.‸\n"}, []string{"UserMessage", "Message"}, nil},
		{"an empty file", []string{"‸"}, nil, []string{"res"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items := complete(t, test.sources...)
			for _, label := range test.want {
				if _, ok := items[label]; !ok {
					t.Errorf("%s is missing from %d names", label, len(items))
				}
			}
			for _, label := range test.not {
				if _, ok := items[label]; ok {
					t.Errorf("%s must not be in the list", label)
				}
			}
		})
	}
}

func TestCompleteGivesTheKindAndTheTypeOfAName(t *testing.T) {
	items := complete(t, strings.Replace(fetch, "BODY", "res.‸", 1))
	got := []gocomplete.Item{items["Body"], items["StatusCode"], items["Cookies"]}
	want := []gocomplete.Item{
		{Label: "Body", Kind: "property", Detail: "io.ReadCloser"},
		{Label: "StatusCode", Kind: "property", Detail: "int"},
		{Label: "Cookies", Kind: "method", Detail: "() []*http.Cookie"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if get := complete(t, strings.Replace(fetch, "BODY", "http.‸", 1))["Get"]; get.Kind != "function" ||
		get.Detail != "(url string) (resp *http.Response, err error)" {
		t.Errorf("http.Get = %+v", get)
	}
}

func TestCompleteFindsAPackageThatTheFileDoesNotImport(t *testing.T) {
	const eino = "import \"github.com/cloudwego/eino/components/tool\"\n"
	tests := []struct{ imports, body, name, path string }{
		{"", "json.", "NewDecoder", "encoding/json"},
		{"import \"fmt\"\n", "rand.", "Intn", "math/rand"},
		{"import \"go.laravel.com/db\"\n", "schema.", "Create", "go.laravel.com/schema"},
		{eino, "schema.", "UserMessage", "github.com/cloudwego/eino/schema"},
		{"import \"net/http\"\n", "http.", "Get", ""},
		{"", "json := 1\n\tjson.", "", ""},
		{"", "nothing.", "", ""},
	}
	for _, test := range tests {
		source := "package main\n\n" + test.imports + "\nfunc f() {\n\t" + test.body
		items, path := gocomplete.Complete([]gocomplete.File{{Name: "main.go", Content: source + "\n}\n"}}, len(source))
		found := slices.ContainsFunc(items, func(i gocomplete.Item) bool { return i.Label == test.name })
		if path != test.path || found != (test.name != "") {
			t.Errorf("%s with %q: import %q, %s in the list: %t", test.body, test.imports, path, test.name, found)
		}
	}
}

func TestCompleteIgnoresAnOffsetOutsideTheFile(t *testing.T) {
	files := []gocomplete.File{{Name: "main.go", Content: "package main\n"}}
	for _, offset := range []int{-1, 14, 1 << 40} {
		if items, _ := gocomplete.Complete(files, offset); items != nil {
			t.Errorf("offset %d gives %+v", offset, items)
		}
	}
	if items, _ := gocomplete.Complete(nil, 0); items != nil {
		t.Errorf("no files give %+v", items)
	}
}

// go test -race finds shared package data that changes during a check.
func TestCompleteWorksForManyLearnersAtOneTime(t *testing.T) {
	for _, path := range []string{"net/http", "go.laravel.com/web", "go.laravel.com/ai", "encoding/json", "github.com/cloudwego/eino/schema", "github.com/cloudwego/eino/flow/retriever/parent"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			if len(complete(t, "package main\n\nimport p \""+path+"\"\n\nvar x = p.‸\n")) == 0 {
				t.Error("no names")
			}
		})
	}
}
