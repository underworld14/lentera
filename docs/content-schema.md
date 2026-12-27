# Content schema (lms-data)

Lentera reads course content from the folder in `CONTENT_DIR`. Media files come from `MEDIA_DIR`.

- On the owner's machine, `CONTENT_DIR=materials/lms-data`. That folder is private and git ignores it.
- In tests and in cloud sessions, use `CONTENT_DIR=tests/fixtures/content`. It is a small, original sample course in the same format.

Never edit the real data by hand. A capture script makes it again.

## Authored courses

Most courses come from the capture. Authored courses are original Lentera courses (LEN-075). Their source is in `materials/authored/<slug>/`, and `capture/export_lms.py` adds them to `lms-data` in the same format. `materials/authored/AUTHORING.md` describes the source format. An authored course has `source: null` in `course.json` and in each lesson. Its Go challenges copy the lesson module of the sandbox image (`runner-image/gomod`) in their setup.

`content:verify --starters` runs the starter code of each challenge. A starter that passes shows a weak test.

## Path rules

- Media paths are relative to the media root, for example `offline/assets/ab12.svg` or `offline/videos/ports-1920x1080.mp4`.
- Paths inside `content` use percent-encoding (a space is `%20`). Decode a path before you open the file.
- In the real data, some `run` commands contain absolute paths of the owner's machine. The runner must not depend on them.

## Files

| File | Content |
|---|---|
| `catalog.json` | All learning paths and all courses. Each course occurs one time. |
| `courses/<slug>/course.json` | Chapters and lesson order. |
| `courses/<slug>/lessons/<lessonId>.json` | One lesson. |
| `index/search.json` | A small index for search. |
| `cli-checks/<slug>.json` | Structured CLI checks for project lessons. |

## catalog.json

```
{ generatedAt, root,
  paths:   [{ id, title, courses: [slug, ...] }],
  courses: [{ slug, title, language, chapterCount, lessonCount,
              quizCount,            // number of quiz questions
              challengeCount,       // lessons with a challenge object
              testedChallengeCount  // challenges with a test file
           }] }
```

One course can be in many paths. The course data occurs one time.

## course.json

```
{ slug, title, language, source,
  chapters: [{ number, title, lessons: [lessonId, ...] }] }
```

## Lesson JSON

`lessonId` is the 3-digit lesson index in the course, a `-`, and the title slug, for example `027-creating-coroutines`. It is stable and safe for URLs. Key progress on the lesson id, not on the path.

A lesson that we add to a captured course has a letter after the index, for example `135a-check-then-act`. The ids of the other lessons do not change. Its `number` comes after the last number of the course, so use the order in `course.json`, not `number`.

```
{ id, course, chapter, chapterTitle,
  number,          // order in the course (1..n)
  lessonInChapter, // order in the chapter
  title, source,   // source = original URL, or null
  kind,            // reading | quiz | challenge | project | mixed
  content,         // clean Markdown
  videos: [{ file, url, title }],
  quiz:   [{ question, options, answerIndex }],
  challenge?: { ... } }
```

Kinds:

- `reading`: text only.
- `quiz`: quiz only.
- `challenge`: code in the editor (starter or tests).
- `project`: checked with the learner CLI (`cliChecks`) or a project folder (`projectDir`).
- `mixed`: a quiz and a challenge or project in one lesson.

### content

- The first `# ...` heading is removed. Other heading levels are not changed.
- Images point to `offline/assets/...`. Course files point to `offline/assets/course_files/...`.
- Code fences are not changed.
- The quiz and the challenge are not in `content`. Read them from `quiz` and `challenge`.

### videos

- `file`: the media path (`offline/videos/...`), or `null`. If `file` is `null`, use `url`.
- The file can be missing from `MEDIA_DIR`. Then the reader uses the Drive player or shows that the video is not available (ticket LEN-063).

### quiz

- `question` and `options` are raw text. They can contain literal HTML tags such as `<u>`. Render them as text, not as HTML.
- `answerIndex` is a 0-based index in `options`.

### challenge

```
{ language,                       // go | python | typescript | javascript | sql | c | yaml | dockerfile | text
  files: { starter:  [{ name, language, content }],   // files the learner edits
           solution: [{ name, language, content }],   // reference solution
           tests:    [{ name, language, content }] }, // read-only test files
  run: { setup: [cmd], test: [cmd], typecheck?: [cmd],
         helpers?: [{ name, path }],                  // helper files to copy into the work folder
         network? },                                  // true: the code calls a public API (LEN-071)
  expectedOutput,                 // string or null
  expectedCommand,                // command that gives expectedOutput, or null
  notes: [string],
  weakTest,                       // true: the tests also pass for the starter code
  truncatedTest,                  // true: the captured test file is cut
  projectDir,                     // folder with the project solution, or null
  projectFiles: [{ name, size }],
  cliChecks }                     // CLI check text, or null
```

- To check a challenge, put the learner files and the test files in a fresh folder. Run `setup`, then `test`.
- If `test` is empty and `expectedOutput` is set, run `expectedCommand` and compare stdout with `expectedOutput`.
- `run` is empty when the lesson has `cliChecks` or no test file.
- If `weakTest` is true, also compare `expectedOutput` (ticket LEN-024).
- If `run.network` is true, the check runs in the network sandbox. Its only way out is the allowlist proxy (ticket LEN-071). `capture/export_lms.py` sets it when the lesson code names a host on its `NETWORK_HOSTS` list. All other checks run with no network.

## index/search.json

```
[{ courseSlug, lessonId, title, chapterTitle, kind }]
```

## cli-checks/&lt;slug&gt;.json

The file has checks for lessons that the CLI or the learner checks: project lessons, and challenge and mixed lessons with `cliChecks`. The types are in the `checkspec` module.

`family` records the shape of the captured check text (`lentera-run`, `state-check`, `input`, `repo`, `interview`, `confirm`, `quiz`). It is informational and nothing branches on it.

```
{ course, lessons: [{ lessonId, title, family, baseUrl,
    steps: [Step], unparsed: [string], needs: [string],
    ignored: [string], solutionText: string }] }   // the last two are not read
```

A `Step` has a `kind`. The kind decides the other fields.

```
cli:  { kind, title, command, captures,
        expect: { exitCode, stdoutContainsAll, stdoutContainsNone, stdoutEquals,
                  stdoutMoreThanLines, stderrContainsAll, jq } }
http: { kind, title, method, url, headers: {name: value}, auth, bodyFormat, body,
        captures,
        expect: { status, bodyContains, bodyNotContains, headers, jsonPaths, jq } }
```

- `title` can be null. The step is then named by its command, or by `METHOD URL`.
- `auth` is `{ type: "basic", user, password }` or null.
- `bodyFormat` is `json`, `form` or null. For `form`, `body` is a JSON object of text values. The CLI sends it as `application/x-www-form-urlencoded`.
- An empty `url` is the base URL itself. A relative `url` needs a base URL.
- `expect.status` is null when the status does not matter. The CLI does not follow redirects, so `302` and `Location` can be checked.
- `expect.headers` is `[{ name, op: "equal" | "contain", value }]`. A header with many values meets the check when one value does.
- `expect.jsonPaths` is `[{ path, op: "eq" | "contains" | "notContains" | "gt", value }]`. `path` is a jq expression. `value` is always text. The first result of `path` is made into text and compared. `gt` compares numbers.
- `expect.jq` is `[{ query, assertions: [{ op: "==" | ">=" | ">" | "<", type: "bool" | "string" | "int", value, text }] }]`. The input is the JSON stdout of a cli step, or the JSON body of an http step. Many JSON values on separate lines make one array, as `jq --slurp` does. The Nth result of `query` must meet the Nth assertion.
- `captures` is `[{ from: "stdout" | "header" | "body", header, path, regex, var }]`. After the step, the CLI saves the value in `var`. `path` is a jq path in a JSON body. `regex` has one group that holds the value.
- A later step uses `${var}` in `command`, `url`, `headers`, `body` and in the values of `expect`. `${baseURL}` is the base URL without a final slash. A `${name}` that no step saved stays in a cli command, because the shell can read it. In an http step it is an error.
- The CLI sends steps in order. A step that fails does not stop the next steps.

The other kinds are manual. The CLI cannot run them:

```
interview:  { kind, title, prompt, criteria }
repo:       { kind, title, check, file, values, workflow, status, head, base, branch }
quiz:       { kind, title, options }
confirm:    { kind, title, options }
input:      { kind, title, rule, values }
transcript: { kind, title, transcriptContains, expect }
```

The platform shows each manual step as an item that the learner ticks on the lesson page. A tick is not saved, and it does not block completion. A kind that is not in this list is manual too.

### How a lesson is completed

`content.GradeOf` decides, for each lesson with a challenge or CLI checks:

| Grade | When | The learner |
|---|---|---|
| can pass | the lesson has a `cli` or `http` step, or the sandbox can check the challenge and the reference is there | must pass the check |
| manual only | the lesson has only manual steps | ticks the items and marks the lesson as done |
| no check | no check of any kind | marks the lesson as done |

The lesson page shows the check panel for every lesson with CLI steps, whatever its kind. The CLI posts one result for each `cli` and `http` step, in order (`Lesson.RunnableSteps`). The lesson passes when all of them pass. `content:check` prints the counts of the three grades.

A check with a relative URL, an empty URL or `${baseURL}` needs a base URL from `baseUrl` of the lesson or from `--base-url`. The CLI asks for `--base-url`.
