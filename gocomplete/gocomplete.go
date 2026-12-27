// Package gocomplete gives the names that fit at the cursor of a Go file.
// It checks the types of the code with go/types and never runs the code.
package gocomplete

import (
	"archive/zip"
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/tools/go/gcexportdata"
)

//go:generate go run ./gen

// typeData holds the exported API of the packages that lessons can import.
//
//go:embed types.zip
var typeData []byte

// File is one Go file of the package.
type File struct {
	Name    string
	Content string
}

// Item is one name. Kind is a completion type of CodeMirror.
type Item struct {
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// cursor is the name that takes the place of the word at the cursor, so that
// unfinished code such as "res." is a selector for the parser.
const cursor = "lenteraCursor"

// Complete gives the names for the byte offset in the first file. The other
// files belong to the same package. The code can have errors. missing is the
// import that the names need when the first file does not have it.
func Complete(files []File, offset int) (names []Item, missing string) {
	if len(files) == 0 || offset < 0 || offset > len(files[0].Content) {
		return nil, ""
	}
	start, end := word(files[0].Content, offset)
	source := files[0].Content[:start] + cursor + files[0].Content[end:]

	packages.mu.Lock()
	defer packages.mu.Unlock()
	fset := token.NewFileSet()
	first, _ := parser.ParseFile(fset, files[0].Name, source, parser.SkipObjectResolution)
	place, ok := find(first)
	if !ok {
		return nil, ""
	}
	parsed := []*ast.File{first}
	for _, f := range files[1:] {
		if file, _ := parser.ParseFile(fset, f.Name, f.Content, parser.SkipObjectResolution); file != nil {
			parsed = append(parsed, file)
		}
	}
	info := &types.Info{
		Types:  map[ast.Expr]types.TypeAndValue{},
		Defs:   map[*ast.Ident]types.Object{},
		Uses:   map[*ast.Ident]types.Object{},
		Scopes: map[ast.Node]*types.Scope{},
	}
	config := types.Config{Importer: packages, Error: func(error) {}}
	pkg, _ := config.Check("main", fset, parsed, info)

	list := &list{pkg: pkg, seen: map[string]bool{}}
	switch {
	case info.Defs[place.ident] != nil:
		// The learner writes a new name.
	case place.selector != nil:
		if name, ok := place.selector.X.(*ast.Ident); ok {
			if imported, ok := info.Uses[name].(*types.PkgName); ok {
				list.scope(imported.Imported().Scope())
				break
			}
			if info.Uses[name] == nil {
				if missing = packages.find(name.Name, first.Imports); missing != "" {
					imported, err := packages.Import(missing)
					if err != nil {
						return nil, ""
					}
					list.scope(imported.Scope())
				}
				break
			}
		}
		list.members(info.Types[place.selector.X].Type)
	default:
		if place.literal != nil {
			list.fields(info.Types[place.literal].Type)
		}
		list.visible(pkg.Scope().Innermost(place.ident.Pos()), place.ident.Pos())
	}
	return list.items, missing
}

// word gives the bounds of the identifier around the offset.
func word(source string, offset int) (start, end int) {
	letter := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	start = len(strings.TrimRightFunc(source[:offset], letter))
	end = len(source) - len(strings.TrimLeftFunc(source[offset:], letter))
	return start, end
}

// place is the identifier at the cursor and the code around it.
type place struct {
	ident    *ast.Ident
	selector *ast.SelectorExpr
	literal  *ast.CompositeLit
}

func find(file *ast.File) (place, bool) {
	var p place
	at := func(e ast.Expr) bool {
		ident, ok := e.(*ast.Ident)
		return ok && ident.Name == cursor
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Name == cursor {
				p.ident = n
			}
		case *ast.SelectorExpr:
			if n.Sel.Name == cursor {
				p.selector = n
			}
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if pair, ok := e.(*ast.KeyValueExpr); ok {
					e = pair.Key
				}
				if at(e) {
					p.literal = n
				}
			}
		}
		return true
	})
	return p, p.ident != nil
}

type list struct {
	pkg   *types.Package
	items []Item
	seen  map[string]bool
}

// add adds a name that the lesson can use. The first object with a name
// hides the later ones.
func (l *list) add(object types.Object, method bool) {
	name := object.Name()
	if name == "_" || name == cursor || l.seen[name] || (object.Pkg() != nil && object.Pkg() != l.pkg && !object.Exported()) {
		return
	}
	l.seen[name] = true
	item := Item{Label: name}
	switch object := object.(type) {
	case *types.Func:
		item.Kind = "function"
		if method {
			item.Kind = "method"
		}
		item.Detail = strings.TrimPrefix(l.typeName(object.Type()), "func")
	case *types.Builtin:
		item.Kind, item.Detail = "function", "builtin"
	case *types.Var:
		item.Kind = "variable"
		if object.IsField() {
			item.Kind = "property"
		}
		item.Detail = l.typeName(object.Type())
	case *types.Const:
		item.Kind, item.Detail = "constant", l.typeName(object.Type())
	case *types.Nil:
		item.Kind = "constant"
	case *types.TypeName:
		item.Kind = "type"
		if object.Pkg() != nil {
			switch object.Type().Underlying().(type) {
			case *types.Struct:
				item.Detail = "struct"
			case *types.Interface:
				item.Detail = "interface"
			}
		}
	case *types.PkgName:
		item.Kind, item.Detail = "namespace", object.Imported().Path()
	}
	l.items = append(l.items, item)
}

func (l *list) typeName(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string {
		if p == l.pkg {
			return ""
		}
		return p.Name()
	})
}

func (l *list) scope(scope *types.Scope) {
	for _, name := range scope.Names() {
		l.add(scope.Lookup(name), false)
	}
}

// visible adds each name that the code at pos can use, the nearest first.
func (l *list) visible(scope *types.Scope, pos token.Pos) {
	for s := scope; s != nil; s = s.Parent() {
		for _, name := range s.Names() {
			// LookupParent skips a local name that is declared after pos.
			if _, object := s.LookupParent(name, pos); object != nil {
				l.add(object, false)
			}
		}
	}
}

// members adds the fields and the methods of a value of type t.
func (l *list) members(t types.Type) {
	if t == nil {
		return
	}
	l.fields(t)
	methods := types.NewMethodSet(t)
	if _, pointer := t.Underlying().(*types.Pointer); !pointer && !types.IsInterface(t) {
		methods = types.NewMethodSet(types.NewPointer(t))
	}
	for method := range methods.Methods() {
		l.add(method.Obj(), true)
	}
}

// fields adds the fields of a struct, then the fields of its embedded
// structs, one level after the other.
func (l *list) fields(t types.Type) {
	seen := map[*types.Struct]bool{}
	for level := []types.Type{t}; len(level) > 0; {
		var next []types.Type
		for _, t := range level {
			if t == nil {
				continue
			}
			if pointer, ok := t.Underlying().(*types.Pointer); ok {
				t = pointer.Elem()
			}
			s, ok := t.Underlying().(*types.Struct)
			if !ok || seen[s] {
				continue
			}
			seen[s] = true
			for field := range s.Fields() {
				l.add(field, false)
				if field.Embedded() {
					next = append(next, field.Type())
				}
			}
		}
		level = next
	}
}

// packages reads the type data of a package at its first import and keeps it.
// A read also changes the packages that it refers to, so mu covers a whole
// type check.
var packages = &importer{fset: token.NewFileSet(), loaded: map[string]*types.Package{}}

type importer struct {
	mu      sync.Mutex
	archive *zip.Reader
	fset    *token.FileSet
	loaded  map[string]*types.Package
}

// find gives the path of the package that a name most likely means: first the
// standard library, then the framework that the file already imports.
func (i *importer) find(name string, imports []*ast.ImportSpec) string {
	if i.open() != nil {
		return ""
	}
	rank := func(p string) int {
		root, _, _ := strings.Cut(p, "/")
		if !strings.Contains(root, ".") {
			return 0
		}
		if slices.ContainsFunc(imports, func(s *ast.ImportSpec) bool { return strings.HasPrefix(s.Path.Value, `"`+root) }) {
			return 1
		}
		return 2
	}
	found := ""
	for _, file := range i.archive.File {
		p := file.Name
		if path.Base(p) == name && (found == "" ||
			cmp.Or(cmp.Compare(rank(p), rank(found)), cmp.Compare(len(p), len(found)), cmp.Compare(p, found)) < 0) {
			found = p
		}
	}
	return found
}

func (i *importer) open() error {
	if i.archive != nil {
		return nil
	}
	archive, err := zip.NewReader(bytes.NewReader(typeData), int64(len(typeData)))
	i.archive = archive
	return err
}

func (i *importer) Import(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg := i.loaded[path]; pkg != nil && pkg.Complete() {
		return pkg, nil
	}
	if err := i.open(); err != nil {
		return nil, err
	}
	file, err := i.archive.Open(path)
	if err != nil {
		return nil, errors.New("package " + path + " is not in the sandbox")
	}
	defer file.Close()
	pkg, err := gcexportdata.Read(file, i.fset, i.loaded, path)
	if err != nil {
		return nil, fmt.Errorf("type data of %s: %w", path, err)
	}
	return pkg, nil
}
