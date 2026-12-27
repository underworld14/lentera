package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/runner"
	"app/services"
	"app/tests"
)

// New test file: no command had a test before. The command is the owner
// check of LEN-010 on the real materials.
func TestContentCheckReadsTheFixture(t *testing.T) {
	tests.New(t).Command("content:check").
		AssertSuccessful().
		AssertOutputContains("2 courses, 12 lessons, 0 errors").
		AssertOutputContains("Lessons with a challenge or CLI checks: 7 can pass, 1 manual only, 2 no check")
}

func TestContentCheckFailsWhenContentDirIsMissing(t *testing.T) {
	tests.New(t, laraveltest.Env(map[string]string{"CONTENT_DIR": ""})).Command("content:check").
		AssertFailed().
		AssertErrorOutputContains("CONTENT_DIR is not set")
}

func TestSandboxRestartStartsANewContainer(t *testing.T) {
	client := tests.New(t)
	fake := &runner.Fake{}
	services.From(client.Context()).Sandbox = fake
	client.Command("sandbox:restart").AssertSuccessful().AssertOutputContains("The sandbox container is new.")
	if fake.Restarts != 1 {
		t.Errorf("restarts = %d", fake.Restarts)
	}
}
