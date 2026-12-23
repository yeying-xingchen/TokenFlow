package repository

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type configuredTimezone struct {
	location *time.Location
}

func (z configuredTimezone) timezoneLocation() *time.Location {
	if z.location != nil {
		return z.location
	}
	return timezone.Location()
}

func (z configuredTimezone) groupUsageDate(at time.Time) string {
	return at.In(z.timezoneLocation()).Format("2006-01-02")
}
