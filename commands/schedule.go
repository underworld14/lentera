package commands

import (
	"context"

	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	// 21:00 UTC is 04:00 in Asia/Jakarta, which has no daylight saving time.
	s.Command("sandbox:restart").DailyAt("21:00").WithoutOverlapping()
}
