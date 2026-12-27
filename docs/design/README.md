# Design

The UI design source is the **Lentera UI spike** canvas: https://claude.ai/artifact/Wnx3a943Gt7vDA7o3JvzP8 (private to the owner). There is no Figma file.

The screens show real lesson text, so they are not in this public repo. The owner's computer has a copy of the canvas in `materials/internal-docs/design/`. Copied on 2026-12-13 from canvas version `1797140536-5882`. The Admin boards were added on 2026-12-14 from canvas version `1797219460-3b33`.

- `screens/*.dc.html` — one file per artboard group. Read the markup and the inline styles as the spec. They load `./support.js` from the canvas runtime, which is not in this repo, so they do not render here.
- `canvas.json` — the board list and order.
- `screens/Tokens.dc.html` — colors, type and spacing. Map them to the shadcn-svelte variables in `resources/css/app.css`.
- `screens/States.dc.html` — error and empty states for all pages.
- `kampung.md` — the approved design that shows progress as light (LEN-105 to LEN-108).

Rules:

1. Build with shadcn-svelte components and Tailwind tokens. Do not copy the mockup markup as it is.
2. Every page has light and dark modes.
3. Keep the text short: title, the important fact, the action.
4. Open decision: the owl character in onboarding (ticket LEN-007). Do not build the character picker until LEN-007 is done.

| Screens | Svelte page |
|---|---|
| `Main`, `HomeNew`, `Milestones` | `Dashboard` |
| `Onboarding`, `Placement` | `Onboarding/Start`, `Onboarding/Placement` |
| `Paths`, `PathDetail`, `Roles` | `Paths/Index`, `Paths/Show` |
| `Course` | `Courses/Show` |
| `Reader`, `ReaderLight`, `ReaderMobile`, `ReaderTutor` | `Lessons/Read` |
| `Quiz` | `Lessons/Quiz` |
| `Challenge`, `ChallengeLight`, `Tutor` | `Lessons/Challenge` |
| `Project` | `Lessons/Project` |
| `Complete`, `CompleteChapter` | dialogs in `Lessons/*` |
| `PracticeHome`, `PracticeNew`, `SkillMap` | `Practice/Index`, `Practice/Skills` |
| `PracticeProblem`, `PracticeCheck`, `Explain`, `ReviewAI` | `Practice/Problem` |
| `PracticeResult`, `PracticeResultFail`, `PracticeGenerate` | `Practice/Result`, `Practice/Generate` |
| `PhoneQueue`, `PhoneReview` | phone layouts of `Practice/*` |
| `Search`, `Settings` | command dialog, `Settings` |
| `Tokens`, `States` | `resources/css/app.css` and shared components |
| `AdminStudents`, `AdminStudentsLight`, `AdminStudentsEmpty`, `AdminStudentAdd` | `Admin/Students/Index` (LEN-087) |
| `AdminStudentDialogs` | dialogs in `Admin/Students/*` (LEN-088) |
| `AdminStudentProgress` | `Admin/Students/Show` (LEN-089) |
| `ChangePasswordFirst` | `Auth/NewPassword` (LEN-086) |
