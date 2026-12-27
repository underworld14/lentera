package models

import (
	"time"
	_ "time/tzdata" // The binary runs on hosts with no zone files.
)

// StudyZone is the time zone of the learner. Streaks, daily goals and the
// monthly tutor budget count days in it.
var StudyZone = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	return loc
}()

// StudyMonth returns the month of t in StudyZone, for example "2026-12".
func StudyMonth(t time.Time) string {
	return t.In(StudyZone).Format("2006-01")
}

// StudyDayEnd returns the end of the study day of t: the next midnight in
// StudyZone.
func StudyDayEnd(t time.Time) time.Time {
	y, m, d := t.In(StudyZone).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, StudyZone)
}
