package feature_test

import (
	"testing"

	"app/database/factories"
	"app/runner"
	"app/services"
	"app/tests"
)

// LEN-092: sandbox:load queues one run per student, prints the waits and
// deletes its runs. Here the queue is sync, so the numbers are near zero;
// the real numbers come from a worker with Docker.
func TestTheSandboxLoadCommandMeasuresAndCleansUp(t *testing.T) {
	client := tests.New(t)
	fake := &runner.Fake{Func: passWhenSolved}
	services.From(client.Context()).Sandbox = fake
	client.Create(factories.User.State(factories.Admin))

	client.Command("sandbox:load --students 3").AssertSuccessful().
		AssertOutputContains("Queue 3 runs of sample-go-basics/").
		AssertOutputContains("Longest queue wait:").
		AssertOutputContains("with 3 students.")
	if got := len(fake.Jobs()); got != 3 {
		t.Errorf("sandbox jobs = %d, want 3", got)
	}
	client.AssertDatabaseEmpty("runs")

	client.Command("sandbox:load --students 0").AssertFailed()
	client.Command("sandbox:load --course sample-go-basics --lesson 001-welcome").AssertFailed().
		AssertErrorOutputContains("has no check to run")
}
