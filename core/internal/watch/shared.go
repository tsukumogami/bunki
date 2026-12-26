package watch

import "time"

// Read is a koto read that ended, as the reads the Loop shares with the page's
// routes tell it.
type Read[A any] struct {
	// Number is higher than that of every read that started before this one,
	// and never 0.
	Number int

	Began, Ended time.Time
	Answer       A

	// Ago is how long ago it began, as the Loop is told. Like Rest it's a length,
	// which a clock that's set in the meantime doesn't change.
	Ago time.Duration

	// Rest is for how much longer koto isn't run for the same thing again, 0
	// when it can be at once. It's a length and no time of day, so a clock that's
	// set in the meantime makes it no longer and no shorter.
	Rest time.Duration
}
