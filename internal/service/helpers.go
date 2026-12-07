package service

import (
	"time"

	"attribution/internal/timewin"
)

func windowOf(t time.Time) string { return timewin.WindowForEvent(t) }
