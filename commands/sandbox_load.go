package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/content"
	"app/jobs"
	"app/models"
	"app/runner"
	"app/services"
)

// slowWait is the queue wait that LEN-092 calls too long for a student.
const slowWait = 10 * time.Second

// SandboxLoad measures the sandbox queue when several students start a run
// at the same time (LEN-092). It queues one run per student with the
// starter files of a lesson, waits for the worker, prints how long each run
// waited in the queue, and deletes the runs. It needs a running worker
// (queue:work) and Docker. It changes no setting. Run it while no student
// is active: other jobs in the queue (runs, formats, problem generation)
// add to the wait.
type SandboxLoad struct {
	students       int
	course, lesson string
	user           string
	timeout, poll  time.Duration
}

func (*SandboxLoad) Name() string { return "sandbox:load" }
func (*SandboxLoad) Description() string {
	return "Measure the sandbox queue wait when several students run code at the same time"
}

func (p *SandboxLoad) Flags(flags *flag.FlagSet) {
	flags.IntVar(&p.students, "students", 3, "The runs to start at the same time, one for each student")
	flags.StringVar(&p.course, "course", "", "The course of the lesson (default: the first course with a checkable lesson)")
	flags.StringVar(&p.lesson, "lesson", "", "The lesson to run (default: the first checkable lesson of the course)")
	flags.StringVar(&p.user, "user", "", "The email of the user who owns the test runs (default: the first admin)")
	flags.DurationVar(&p.timeout, "timeout", 5*time.Minute, "Stop waiting after this time")
	flags.DurationVar(&p.poll, "poll", 100*time.Millisecond, "How often to read the run status")
}

// loadRun is one measured run.
type loadRun struct {
	id               int64
	queued           time.Time
	started, done    time.Duration
	seenStart, final bool
	status           string
}

func (p *SandboxLoad) Run(ctx context.Context, c *console.Console) error {
	if p.students < 1 || p.students > 20 {
		return errors.New("--students must be from 1 to 20")
	}
	user, err := commandUser(ctx, p.user)
	if err != nil {
		return err
	}
	lesson, err := loadLesson(services.From(ctx).Content, p.course, p.lesson)
	if err != nil {
		return err
	}
	files := make([]runner.File, 0, len(lesson.Challenge.Files.Starter))
	for _, f := range lesson.Challenge.Files.Starter {
		files = append(files, runner.File{Name: f.Name, Content: f.Content})
	}

	runs := make([]*loadRun, 0, p.students)
	defer func() {
		ids := make([]int64, 0, len(runs))
		for _, r := range runs {
			ids = append(ids, r.id)
		}
		if len(ids) == 0 {
			return
		}
		// Stop the runs that did not end first: the worker cancels a stopped
		// run at once, so a timeout does not keep the sandbox busy.
		bg := context.WithoutCancel(ctx)
		_, _ = db.Table("runs").WhereIn("id", ids).WhereIn("status", []string{models.RunQueued, models.RunRunning}).
			Update(bg, db.Values{"status": models.RunStopped, "outcome": models.RunStopped})
		_, _ = db.Table("runs").WhereIn("id", ids).Delete(bg)
	}()
	// Save all runs first, then dispatch them together, as students who
	// press Run in the same second.
	for range p.students {
		run := models.Run{
			UserID: user.ID, CourseSlug: lesson.Course, LessonID: lesson.ID,
			Mode: models.RunModeRun, Status: models.RunQueued,
		}
		run.Files.V = files
		if err := model.Create(ctx, &run); err != nil {
			return err
		}
		runs = append(runs, &loadRun{id: run.ID})
	}
	c.Linef("Queue %d runs of %s/%s for %s.", p.students, lesson.Course, lesson.ID, user.Email)
	for _, r := range runs {
		r.queued = time.Now()
		if _, err := queue.Dispatch(ctx, jobs.RunChallenge{RunID: r.id}); err != nil {
			return err
		}
	}

	deadline := time.Now().Add(p.timeout)
	for {
		left := 0
		for _, r := range runs {
			if r.final {
				continue
			}
			run, err := model.Find[models.Run](ctx, r.id)
			if err != nil {
				return err
			}
			now := time.Since(r.queued)
			if !r.seenStart && run.Status != models.RunQueued {
				r.seenStart, r.started = true, now
			}
			if run.Final() {
				r.final, r.done, r.status = true, now, run.Status
				continue
			}
			left++
		}
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d runs did not end in %s: check that the worker (queue:work) and Docker run", left, p.timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.poll):
		}
	}

	rows := make([][]string, 0, len(runs))
	var waits []time.Duration
	for i, r := range runs {
		waits = append(waits, r.started)
		rows = append(rows, []string{
			fmt.Sprint(i + 1), seconds(r.started), seconds(r.done - r.started), seconds(r.done), r.status,
		})
	}
	c.Table([]string{"Run", "Queue wait", "Run time", "Total", "Status"}, rows)
	worst := slices.Max(waits)
	c.Linef("Longest queue wait: %s with %d students.", seconds(worst), p.students)
	if worst > slowWait {
		c.Linef("A run waited more than %s. Propose a change to the owner (for example a second worker or more sandbox concurrency). Do not change it without an OK.", seconds(slowWait))
	}
	return nil
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%.1f s", d.Seconds())
}

// loadLesson finds the lesson of the flags, or the first lesson that the
// sandbox can check.
func loadLesson(store *content.Store, course, lesson string) (content.Lesson, error) {
	if course != "" && lesson != "" {
		l, err := store.Lesson(course, lesson)
		if err != nil {
			return l, err
		}
		if !runner.Checkable(l.Challenge) {
			return l, fmt.Errorf("the lesson %s/%s has no check to run", course, lesson)
		}
		return l, nil
	}
	courses := []string{course}
	if course == "" {
		catalog, err := store.Catalog()
		if err != nil {
			return content.Lesson{}, err
		}
		courses = courses[:0]
		for _, c := range catalog.Courses {
			courses = append(courses, c.Slug)
		}
	}
	for _, slug := range courses {
		c, err := store.Course(slug)
		if err != nil {
			return content.Lesson{}, err
		}
		for _, id := range c.LessonIDs() {
			l, err := store.Lesson(slug, id)
			if err != nil {
				return l, err
			}
			if runner.Checkable(l.Challenge) {
				return l, nil
			}
		}
	}
	return content.Lesson{}, errors.New("no lesson has a check to run: give --course and --lesson")
}
