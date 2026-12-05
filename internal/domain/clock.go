package domain

import "time"

// Clock tells the time: everything timed reads it, so tests run on a fake one.
type Clock interface {
	Now() time.Time
}

// SystemClock is the real time, in UTC.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }
