# Practice engine

The practice engine is in `practice/`. It has three parts:

1. The problem bank (LEN-053).
2. Elo ratings per concept (LEN-054).
3. The FSRS review queue (LEN-055).

## Problem bank

### Source and license

The bank starts with the problems of [exercism/problem-specifications](https://github.com/exercism/problem-specifications). That repository has the MIT license, Copyright (c) 2014, 2019, 2021 Exercism. Each problem record keeps the credit:

- `source` is `exercism/problem-specifications/exercises/<slug>`.
- `license` is `MIT`.

The problem text is not in this repo. Clone the repository to `$MATERIALS_DIR/problem-specifications` and run the import:

```bash
git clone https://github.com/exercism/problem-specifications materials/problem-specifications
go run . practice:import            # then: go run . queue:work
go run . practice:import -v         # also lists each skipped language
go run . practice:import --no-verify
```

The command prints the counts: exercises, imported, skipped (with the reasons) and the error cases that it left out. Run it again after a `git pull` of the clone. A second import updates the text and the tests, and keeps the Elo rating of each problem.

### From canonical data to tests

`practice.ParseCanonical` reads `canonical-data.json`:

- It makes the nested case groups flat. The description of a case is `group → case`.
- It drops a case that a later case `reimplements`.
- It drops a case that expects `{"error": ...}`. The import report counts these.
- All cases must call one `property` with the same input keys in the same order.
- The values must be an int, a float, a string, a bool, or a flat list of one of these.

A problem that does not fit is skipped, with the reason in the report. A problem with an integer that a JavaScript number cannot hold exactly (more than 2^53 − 1) skips TypeScript only.

`practice.Generate` makes one challenge per language: a starter file that returns the zero value, and a test file with all cases.

| Language | Starter | Tests | Test command |
|---|---|---|---|
| Go | `solution.go` | `solution_test.go`, a table test | `go test ./...` |
| Python | `solution.py` | `test_solution.py`, pytest parametrize | `python -m pytest -q` |
| TypeScript | `solution.ts` | `solution.test.ts`, run with tsx | `tsx solution.test.ts` |

Float results pass when they are within 0.01 of the expected value.

### Concepts and start rating

`practice/problems.json` gives the concept tags and the start rating of each slug. A slug that is not in the file gets the concept `basics` and the rating 1200. Edit the file and import again to change the tags. The rating of a problem that is already in the bank does not change.

### Verification

Exercism has no reference solutions, so the 3-mutant check of the generated problems (LEN-056) cannot apply. The `VerifyProblem` job checks each language in the sandbox:

1. The test file builds and runs. The output must show the test failures of that language, not a build error.
2. The empty starter fails the tests. A starter that passes shows a weak test.

A language that fails the check is `rejected`, with the reason. A problem is `verified` when one or more of its languages is verified. The picker uses only verified languages.

## Elo ratings

`practice/elo.go` keeps an Elo rating per user and concept (`practice_ratings`) and one per problem (`practice_problems.rating`).

- The start rating of a user in a concept is 1000. The start rating of a problem comes from `problems.json`.
- The user rating for a problem is the mean of the user ratings of its concepts.
- The expected success is `E = 1 / (1 + 10^((Rp − Ru) / 400))`.
- A rated attempt changes each concept rating of the user by `32 × (S − E)` and the problem rating by `−16 × (S − E)`. S is 1 for a pass and 0 for a fail.

### Rated attempts

A submit of a practice problem (`mode: submit`) is an attempt. A plain run is not. Only the first attempt of a problem in a study day is rated. The study day is the date in Asia/Jakarta (`models.StudyDay`), so it changes at 00:00 WIB, not at 00:00 UTC. Later attempts of the same problem on the same day are saved, but they change no rating. The unique key `(user_id, problem_id, rated_on)` keeps one rated attempt per day.

A run that ends with the time limit or the memory limit is a failed attempt.

### The next problem

`practice.Next` picks a new problem for the user in one language:

1. The problem is verified in that language.
2. The user has no attempt of it yet. Tried problems come back through the review queue.
3. All its concepts are unlocked.
4. Its expected success is nearest 70%. On a tie, the lowest id wins.

### Concept unlock

A JSON file maps each concept to the lessons that unlock it, as `course-slug/lesson-id`:

```json
{
  "loops": ["go-basics/004-sum-a-slice"],
  "strings": ["go-basics/004-sum-a-slice", "go-basics/005-count-words"]
}
```

- A concept unlocks when the user completed all its lessons.
- A concept that the file does not list is unlocked.
- If the file does not exist, all concepts are unlocked.

The file is `$MATERIALS_DIR/practice-concepts.json`, or the path in `PRACTICE_CONCEPTS`. It names private lessons, so it is not in the repo. Tests use `tests/fixtures/practice-concepts.json`.

## Review queue

`practice/review.go` keeps one FSRS card per user and problem (`practice_reviews`), with `github.com/open-spaced-repetition/go-fsrs/v4` and its default parameters. The short-term steps in minutes are off, because only one attempt of a problem in a day is rated.

- The first rated attempt of a problem makes its card.
- Each rated attempt reviews the card: `Good` for a pass, `Again` for a fail. FSRS sets the next due time.
- Unrated attempts (the second and later attempts of the day) do not change the card.
- A rated attempt is a review when the card was due by the end of the study day. `practice_attempts.review` marks it.

`practice.DueReviews` gives the queue of the study day:

- The cards due before the next midnight in Asia/Jakarta, the most overdue first. A card due at 15:00 shows from 00:00 of its day.
- Only problems that are still verified.
- At most 20 reviews a day. The reviews done today count against the 20. `waiting` counts the due problems that the limit keeps out. They come on a later day.

## Problem generator

`practice/generator.go`, `practice/generation.go` and `practice/mutate.go` make new problems with the LLM. The `GenerateProblem` job runs `practice.Produce` for one row of `practice_generations`. Its status goes from `generating` to `verifying`, then to `ready` or `rejected`.

1. The job asks the LLM with the `practice-generator` agent of the `tutor` package (`GENERATOR_MODEL`, or `LLM_MODEL` when it is empty) in JSON mode, with `provider.require_parameters: true`. The reply is one object: `{title, statement, property, cases: [{description, input, expected}], reference}`. The input keys give the parameters in order. The tokens count in `tutor_usage`.
2. The reply goes through `ParseCanonical` and `Generate`, as the bank problems do. It must have 4 to 30 cases and no error cases. The reference becomes the solution file. It is never in a page.
3. Each case gets a key: the compact JSON of the inputs and the expected result. The hash is the SHA-256 of the sorted keys, so the order of the cases, their descriptions and the function name do not change it. The same hash as a bank problem is a duplicate.
4. The sandbox runs the reference. It must pass.
5. The sandbox runs the mutants: the empty starter (the zero value), and up to 8 copies of the reference with one change each: a flipped comparison (`<` to `<=`, `==` to `!=`, and so on), an integer literal plus one, or `+` changed to `-` (and back). Strings and comments do not change. A mutant is killed when the tests run and fail, or when it times out. A mutant that does not build does not count. At least 3 mutants must be killed.
6. The problem is saved as `verified` in the one language, with the source `generated`, the concept of the request and a rating that gives the user 70% expected success (the user rating minus 147).

Reject codes: `offline`, `llm_error` (the job failed after its tries), `bad_json`, `duplicate`, `reference_fails`, `weak_tests`. Each reject is logged with `slog.Warn`.

### Variety, overlap and flags

- Each request gets a random mix: the concept, a pattern (for example "two pointers"), a story theme and a constraint. The mix is saved with the generation and goes into the prompt.
- A new problem is rejected with `overlap` when more than 50% of its case keys are also case keys of one bank problem. `practice:import` saves the case keys of the imported problems too, so a copy of an Exercism problem is found.
- `GET /practice/generations/rejects` counts the rejects of each code.
- The learner can flag a bad problem. `practice.Next` and `practice.DueReviews` leave flagged problems out. The first flag reason stays.

## Review AI code and explanations

- Review AI code: while the generator runs the mutants, it keeps the first mutant (not the starter) for which only one test fails, with the name of that test (`practice_problems.review_ai`). The learner gets the buggy code and fixes it. The fix goes to the normal runs endpoint of the problem. A pass means that the fix passes all tests. Send it with `mode: "run"`, so it is not a rated attempt.
- Explain your solution: the learner explains the code of a passed run of the problem. The tutor grades it from 0 to 3 in JSON mode, with the tutor rate limit and the monthly token cap. The grade and the feedback are saved in `practice_explanations`.

## Go API

| Function | Does |
|---|---|
| `practice.Import(dir)` / `practice.Save(ctx, drafts)` | Read the problem specifications and save them. |
| `practice.VerifyProblem(ctx, sandbox, id)` | Check the pending languages of one problem. The `VerifyProblem` job calls it. |
| `practice.Next(ctx, userID, language)` | The next new problem. |
| `practice.RecordAttempt(ctx, userID, problemID, language, runID, passed)` | Save an attempt. Rate it and review its card when it is the first of the day. |
| `practice.Ratings(ctx, userID)` / `practice.Locked(ctx, userID)` / `practice.Concepts(ctx)` | Concept ratings, locked concepts with their lessons, all concepts. |
| `practice.DueReviews(ctx, userID)` | The review queue of the study day. |
| `practice.Expected`, `practice.UpdateElo`, `practice.UserRating` | The Elo math. |
| `practice.Produce(ctx, llm, sandbox, generationID)` | Run one generation. The `GenerateProblem` job calls it. |
| `practice.ParseGenerated`, `practice.CheckGenerated`, `practice.Mutants` | Read the LLM reply, check it in the sandbox, make the mutants. |
| `practice.Flag(ctx, problemID, reason)` / `practice.RejectCounts(ctx)` | Flag a problem. Count the rejects of each code. |

## HTTP routes

All routes need a signed-in user and send JSON.

| Route | Gives |
|---|---|
| `GET /practice/pick?language=go` | The next problem, the user rating and the expected success. `problem` is null when no problem fits. |
| `GET /practice/problems/{problem}` | Title, statement, concepts, rating, source, license, and the signature, starter files and test files of each verified language. |
| `POST /practice/problems/{problem}/runs` | `{language, mode, files}`. 202 with `{id, status, events}`. Read `/runs/{id}/events` as for a lesson run. |
| `GET /practice/ratings` | Each concept with the user rating, `locked`, and the lessons that still lock it. |
| `GET /practice/reviews` | `{limit, done, waiting, due: [{problemId, slug, title, concepts, languages, due, reps, lapses}]}`. |
| `POST /practice/generations` | `{concept, language}`. 202 with `{id, status, url}`. At most `GENERATIONS_PER_HOUR` (20) a user in an hour. |
| `GET /practice/generations/{id}` | `{id, status, concept, language, problemId, reason, createdAt}`. `problemId` is set when ready, `reason` when rejected. |
| `GET /practice/generations` | The latest 20 generations of the user, the newest first. |
| `GET /practice/generations/rejects` | `{total, codes: {code: count}}`. |
| `POST /practice/problems/{problem}/flag` | `{reason}`. 204. |
| `GET /practice/problems/{problem}/review-ai` | `{language, file, code, targetTest}`. 404 when the problem has none. |
| `POST /practice/problems/{problem}/explanations` | `{text, runId}`. 200 with `{id, grade, maxGrade, feedback}`. 422 when the run is not a passed run of the user for the problem. 503 with `{offline: true}` when the tutor is offline. |

The run state of a finished practice submit has `practice: {problemId, passed, rated, expected, ratingChange, review, nextReview}`.
