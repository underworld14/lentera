package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/content"
)

// XP sources. Each source keys its awards, so one key gives XP one time.
const xpSourceLesson = "lesson"

// DefaultDailyGoalXP is the daily goal of a new user.
const DefaultDailyGoalXP = 50

// XPEvent is one XP award.
type XPEvent struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Source    string    `json:"source"`
	SourceKey string    `json:"source_key"`
	XP        int       `json:"xp" db:"xp"`
	EarnedOn  string    `json:"earned_on"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (XPEvent) TableName() string {
	return "xp_events"
}

// LessonXP is the XP for the first completion of a lesson of a kind. A
// quiz gives less, as in the design.
func LessonXP(kind string) int {
	if kind == content.KindQuiz {
		return 5
	}
	return 10
}

// AddLessonXP gives the XP of a lesson one time. It returns the XP that it
// gave now, or 0 when the lesson gave XP before. A lesson whose solution
// the user saw gives 0 XP, but its event still counts as a study day.
func AddLessonXP(ctx context.Context, userID int64, courseSlug, lessonID, kind string) (int, error) {
	now := date.Now(ctx)
	xp := LessonXP(kind)
	saw, err := SawSolution(ctx, userID, courseSlug, lessonID)
	if err != nil {
		return 0, err
	}
	if saw {
		xp = 0
	}
	inserted, err := db.Table("xp_events").InsertOrIgnore(ctx, db.Values{
		"user_id":    userID,
		"source":     xpSourceLesson,
		"source_key": courseSlug + "/" + lessonID,
		"xp":         xp,
		"earned_on":  StudyDay(now),
		"created_at": now,
		"updated_at": now,
	})
	if err != nil || inserted == 0 {
		return 0, err
	}
	return xp, nil
}

// StudyDay returns the day of t in StudyZone, for example "2026-12-13".
func StudyDay(t time.Time) string {
	return t.In(StudyZone).Format(time.DateOnly)
}

// DailyProgress is the data of the daily goal ring, the streak and the
// lamps of the week.
type DailyProgress struct {
	TodayXP int `json:"todayXp"`
	GoalXP  int `json:"goalXp"`
	Streak  int `json:"streak"`
	TotalXP int `json:"totalXp"`
	// Week holds the last seven study days. The last one is today.
	Week []WeekDay `json:"week"`
}

// WeekDay is one study day. Studied is true when the day counts for the
// streak.
type WeekDay struct {
	Date    string `json:"date"`
	Studied bool   `json:"studied"`
}

// DailyProgressFor counts today's XP, the total XP and the streak of a
// user. The streak counts the days in a row with XP. It ends today, or
// yesterday when the user has no XP today yet, so the streak stays until
// the day is over.
func DailyProgressFor(ctx context.Context, user *User) (DailyProgress, error) {
	progress := DailyProgress{GoalXP: user.DailyGoalXP, Week: make([]WeekDay, 7)}
	if progress.GoalXP <= 0 {
		progress.GoalXP = DefaultDailyGoalXP
	}

	type dayXP struct {
		EarnedOn string
		XP       int `db:"xp"`
	}
	days, err := db.Table("xp_events").
		Select("earned_on").
		SelectRaw("sum(xp) as xp").
		WhereEq("user_id", user.ID).
		GroupBy("earned_on").
		OrderByDesc("earned_on").
		Get[dayXP](ctx)
	if err != nil {
		return progress, err
	}

	now := date.Now(ctx)
	today := StudyDay(now)
	for i, day := len(progress.Week)-1, today; i >= 0; i, day = i-1, previousDay(day) {
		progress.Week[i].Date = day
	}
	next := today
	for i, day := range days {
		if w := slices.IndexFunc(progress.Week, func(d WeekDay) bool { return d.Date == day.EarnedOn }); w != -1 {
			progress.Week[w].Studied = true
		}
		progress.TotalXP += day.XP
		if day.EarnedOn == today {
			progress.TodayXP = day.XP
		}
		if i == 0 && day.EarnedOn != today {
			next = StudyDay(now.In(StudyZone).AddDate(0, 0, -1))
		}
		if day.EarnedOn == next && progress.Streak == i {
			progress.Streak++
			next = previousDay(next)
		}
	}
	return progress, nil
}

func previousDay(day string) string {
	t, _ := time.ParseInLocation(time.DateOnly, day, StudyZone)
	return t.AddDate(0, 0, -1).Format(time.DateOnly)
}
