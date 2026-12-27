# Content fixture

A small, original sample course in the `lms-data` format. Tests and cloud agents use it as `CONTENT_DIR`.
It is our own fixture, not course content. The schema is in `docs/content-schema.md`.

- `001` reading with an image and a video whose file is missing (tests the fallback)
- `002` quiz, `005` quiz plus Python challenge
- `003` Go challenge checked by expected output, `004` Go challenge with tests
- `006` project lesson with CLI checks

The second course, `sample-checks`, tests the special checks:

- `001` Go challenge with `weakTest`: the test also passes for the starter code, so the check also compares the expected output
- `002` Go challenge with `truncatedTest` and no reference solution: the learner can mark it as done
- `003` project with `http` steps (a form login, a captured cookie, response checks) and a manual `confirm` step
- `004` challenge kind with a `cli` step and no sandbox test, plus a manual `transcript` step
- `005` mixed kind with only manual steps (`repo`, `interview`): the learner marks it as done
- `006` challenge with no check at all: the learner marks it as done
