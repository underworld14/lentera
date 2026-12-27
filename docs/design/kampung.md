# Kampung: progress as light

Status: approved by the owner on 2026-12-24. The owner also decided:

- A day lamp is lit when the student studied on that day. This is the streak rule.
- Build all the tickets without a stop. This replaces the first decision, one ticket at a time. The owner looks at the results together.
- A quiz shows one question at a time, with steps for the other questions (LEN-117).

Demo: https://claude.ai/artifact/VcPTcNurhtrnLL4Bvsx23s (private to the owner). The names and numbers in the demo are samples.

## Why

The owner wants a look that is more alive and creative, and that gives students energy to learn. The Paths page has a night scene, a trail and lantern characters. The other pages go back to white cards. A done course shows only ticks. The result of a test run has no character.

## Idea

Light is progress. A course is a kampung at night. Each chapter is a house. Each lesson is a window. A window lights when its lesson is done. The wall and roof get their color as the windows light.

## Goals

- A student sees progress as a place, not as a percentage.
- One idea connects the course page, Home, the test result and Practice.

## Not in scope

- No leaderboard, no confetti on each lesson, no automatic sound.
- No motion near the lesson text or in the editor.
- No change to XP, the streak rule, Elo or the review schedule.

## Approaches

| Approach | Points | Trade-off |
|---|---|---|
| **Kampung (chosen)** | 21 | It uses the name, the character and the night colors that exist. It needs one new scene component. |
| Polish only | 5 | It is fast. Home stays flat. |
| A lantern that collects objects | 30+ | It needs separate art for 47 courses. |

## Parts

### 1. Test result (LEN-105)

- The `RunResult` panel gets a night strip with one street lamp for each test.
- The server gives all results at the same time. The strip replays them. The result text shows immediately and does not wait for the strip.
- The replay takes 1 second at most, for any number of tests.
- A passed test lights its lamp. A failed test has a red lamp with a cross, so color is not the only sign. The lantern stops at the first failed test.
- When the output names no failed test (for example a compile error), all lamps stay off and the lantern is sad.
- A lesson with no named test has one lamp for the output.
- Waiting, stopped and error states have no replay. The lantern waits at the start.
- `PracticeWorkspace` uses the same panel, so Practice gets the strip too.

### 2. Course page (LEN-106)

- A `Kampung` component replaces the chapter map on wide screens and the circle grid on phones.
- Each house is a real button. It selects the chapter, as the circles do now. The chapter label for screen readers stays.
- Each window shows the state of its own lesson. A student can do lessons out of order, so a count is not sufficient.
- Windows on one floor: 3 for up to 6 lessons, 4 for up to 12, 5 for more. The largest chapter has 24 lessons, so a house has 5 floors at most.
- Houses wrap into rows. The largest course has 17 chapters.
- Some windows have a cat, a plant or a reader. It shows only when the window is lit. The place comes from the lesson position, so it does not change between visits.
- A done chapter gets a string of lights. The lantern stands at the house of the current lesson.
- After a lesson is done, the next visit to the course page shows the new window light one time.

### 3. Home and seven days (LEN-107)

- The first card of Home becomes a scene with the previous, the current and the next chapter.
- The text under it: the lesson title, "2 lessons left in <chapter>", and Continue.
- The Today card gets seven lamps on a wire, one for each study day in `Asia/Jakarta`. A lamp is lit when the day counts for the streak. The daily goal ring stays.
- `DashboardHandler` sends the three chapters with the state of each lesson. `DailyProgressFor` gives the seven days from the query that it already runs.
- Day one, a done course and a done path each have their own state.

### 4. Practice skill map (LEN-108)

- Each concept has a lamp. Its brightness is the mean FSRS retrievability of the student's cards in that concept.
- A review is due near 90%, so the light is the square of the part above 50%. Then the student sees the difference between 80% and 100%.
- `go-fsrs` v4.1.0 has `Retrievability(card, now)`. A concept with no card has no light and the text "Not started".
- A concept with a due problem shows "Due today" and a Review link to that problem. It uses `DueReviews`, so the limit of 20 reviews in a day stays.
- Locked concepts stay as they are now.

## Rules for all parts

- The scene keeps its night colors in light and dark mode, like the bands on the Paths page.
- UI text is English and short. Each lamp state also has text.
- With `prefers-reduced-motion`, the scene shows the final state with no movement.
- The scene is inline SVG. No image files and no new package.
- The scene uses `LanternBody.svelte`. Do not draw a second lantern.
- New queries filter by the current user. Add a case to `tests/feature/isolation_test.go` for the new Home and Practice data.

## Journeys to test on the real app

1. New student: finish onboarding, open Home, open the course, do lesson 1, go back to the course page. One window is lit.
2. Student in a course: fail a challenge, see where the lantern stops, pass it, then see the new window.
3. Student who ends a chapter: the house is full and the lantern is at the next house.
4. Student who ends a course: all houses are lit and Home offers the next course.
5. Student with a missed day: the lamp of that day is off and the streak number does not change.
6. Student with a due review: open the skill map, do the review, and see a brighter lamp.

Do each journey in light and dark mode, and at 375 px and 1280 px. Check the course page with the largest courses: 167 lessons, and 17 chapters.

## Order

LEN-105, LEN-106, LEN-107, LEN-108. LEN-107 uses the component from LEN-106. The other parts do not depend on each other.
