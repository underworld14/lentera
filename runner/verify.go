package runner

import (
	"context"
	"strings"

	"app/content"
)

// Reference is the result of one reference solution in the sandbox.
type Reference struct {
	Course, Lesson string
	Verdict        Verdict
	Err            error
}

// Pass reports whether the reference solution passed its own check.
func (r Reference) Pass() bool { return r.Err == nil && r.Verdict.Pass() }

// LastLine is the last line of the run output, to show why a run failed.
func (r Reference) LastLine() string {
	if r.Err != nil {
		return r.Err.Error()
	}
	lines := strings.Split(strings.TrimSpace(r.Verdict.Output), "\n")
	return lines[len(lines)-1]
}

// VerifyCourse runs the reference solution of every checkable challenge in
// a course. It proves that the run spec of the content works in this
// sandbox. A lesson with no solution files is skipped.
func VerifyCourse(ctx context.Context, sb Sandbox, store *content.Store, slug string, each func(Reference)) error {
	return verify(ctx, sb, store, slug, false, each)
}

// VerifyStarters runs the starter files of every checkable challenge that
// has a reference solution. A starter that passes shows a weak test: the
// learner passes without any work.
func VerifyStarters(ctx context.Context, sb Sandbox, store *content.Store, slug string, each func(Reference)) error {
	return verify(ctx, sb, store, slug, true, each)
}

func verify(ctx context.Context, sb Sandbox, store *content.Store, slug string, starter bool, each func(Reference)) error {
	course, err := store.Course(slug)
	if err != nil {
		return err
	}
	for _, id := range course.LessonIDs() {
		lesson, err := store.Lesson(slug, id)
		if err != nil {
			return err
		}
		ch := lesson.Challenge
		if ch == nil || !Checkable(ch) || len(ch.Files.Solution) == 0 {
			continue
		}
		// The learner sends every starter file. A solution often has only
		// the changed files, so it goes over the starter files.
		files := make([]File, 0, len(ch.Files.Starter)+len(ch.Files.Solution))
		at := map[string]int{}
		lists := [][]content.File{ch.Files.Starter, ch.Files.Solution}
		if starter {
			lists = lists[:1]
		}
		for _, list := range lists {
			for _, f := range list {
				if i, ok := at[f.Name]; ok {
					files[i].Content = f.Content
					continue
				}
				at[f.Name] = len(files)
				files = append(files, File{Name: f.Name, Content: f.Content})
			}
		}
		v, err := Check(ctx, sb, ch, files)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		each(Reference{Course: slug, Lesson: id, Verdict: v, Err: err})
	}
	return nil
}
