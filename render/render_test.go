package render_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/content"
	"app/render"
)

var update = flag.Bool("update", false, "write the golden files")

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden.html")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./render -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file.\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

func TestFixtureLessonsMatchGoldenFiles(t *testing.T) {
	store := content.New(filepath.Join("..", "tests", "fixtures", "content"))
	course, err := store.Course("sample-go-basics")
	if err != nil {
		t.Fatal(err)
	}
	r := render.New("/media/")
	for _, id := range course.LessonIDs() {
		lesson, err := store.Lesson("sample-go-basics", id)
		if err != nil {
			t.Fatal(err)
		}
		html, err := r.HTML(lesson.Content)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, id, string(html))
	}
}

func TestOutputIsSafeHTML(t *testing.T) {
	html, err := render.New("/media/").HTML(strings.Join([]string{
		"<script>alert(1)</script>",
		`<img src=x onerror="alert(2)">`,
		"[click](javascript:alert(3))",
		"![x](data:text/html;base64,PHNjcmlwdD4=)",
		"Inline <b onclick=\"alert(4)\">bold</b>",
		"```html\n<script>alert(5)</script>\n```",
		"[docs](https://go.dev/doc/)",
		"![diagram](offline/assets/course_files/a%20b.png)",
	}, "\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(html)
	for _, bad := range []string{"<script", "onerror", "onclick", "javascript:", "data:text/html", "<img src=x", "<b "} {
		if strings.Contains(got, bad) {
			t.Errorf("output contains %q:\n%s", bad, got)
		}
	}
	for _, want := range []string{
		`<span class="hl-p">&lt;</span><span class="hl-nt">script</span>`, // code block text is escaped
		`<a href="https://go.dev/doc/" target="_blank" rel="noopener noreferrer">docs</a>`,
		`<img src="/media/offline/assets/course_files/a%20b.png" alt="diagram">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output has no %q:\n%s", want, got)
		}
	}
	golden(t, "unsafe-input", got)
}

func TestCodeBlocksAreHighlighted(t *testing.T) {
	html, err := render.New("/media/").HTML("```go\nfunc main() {}\n```\n\n```\nplain text\n```")
	if err != nil {
		t.Fatal(err)
	}
	got := string(html)
	for _, want := range []string{`<div class="code-block" data-language="go">`, `class="hl-chroma"`, `<span class="hl-kd">func</span>`, `<div class="code-block" data-language="">`} {
		if !strings.Contains(got, want) {
			t.Errorf("output has no %q:\n%s", want, got)
		}
	}
}

func TestCSSHasLightAndDarkThemes(t *testing.T) {
	css := render.CSS()
	if !strings.Contains(css, "\nhtml:not(.dark) .hl-chroma .hl-kd {") || !strings.Contains(css, "\n.dark .hl-chroma .hl-kd {") {
		t.Errorf("css = %s", css[:200])
	}
}

func TestCodeCSSFileIsCurrent(t *testing.T) {
	path := filepath.Join("..", "resources", "css", "code.css")
	if *update {
		if err := os.WriteFile(path, []byte(render.CSS()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != render.CSS() {
		t.Errorf("resources/css/code.css is not current (run go test ./render -update): %v", err)
	}
}
