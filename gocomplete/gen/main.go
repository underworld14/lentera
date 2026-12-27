// Command gen writes types.zip, the type data that package gocomplete
// embeds: the exported API of the standard library and of the modules that
// the lessons use (runner-image/gomod). Run it with "go generate
// ./gocomplete" after a new Go version or a new module version in the
// sandbox image.
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"golang.org/x/tools/go/gcexportdata"
)

const gomod = "../runner-image/gomod"

// private packages cannot be imported by a lesson.
var private = regexp.MustCompile(`(^|/)(internal|vendor)(/|$)`)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// The lessons run on Linux. -trimpath keeps the paths of this machine out.
	// -e skips the packages that need a module that the sandbox does not have.
	list := exec.Command("go", "list", "-e", "-trimpath", "-export",
		"-f", "{{if .Export}}{{.ImportPath}} {{.Export}}{{end}}",
		"std", "go.laravel.com/...", "github.com/cloudwego/eino/...")
	list.Dir = gomod
	list.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64")
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		return err
	}

	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	archive.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	fset := token.NewFileSet()
	packages := map[string]*types.Package{}
	count := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.SplitN(strings.TrimSpace(line), " ", 2)
		path, file := fields[0], fields[1]
		if private.MatchString(path) {
			continue
		}
		pkg, err := read(file, path, fset, packages)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		entry, err := archive.Create(path)
		if err != nil {
			return err
		}
		if err := gcexportdata.Write(entry, fset, pkg); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		count++
	}
	if err := archive.Close(); err != nil {
		return err
	}
	fmt.Printf("types.zip: %d packages, %d KB\n", count, data.Len()>>10)
	return os.WriteFile("types.zip", data.Bytes(), 0o644)
}

func read(file, path string, fset *token.FileSet, packages map[string]*types.Package) (*types.Package, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r, err := gcexportdata.NewReader(f)
	if err != nil {
		return nil, err
	}
	return gcexportdata.Read(r, fset, packages, path)
}
