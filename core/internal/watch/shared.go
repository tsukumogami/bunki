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

	// Rest is until when koto isn't run for the same thing again, zero when it
	// can be at once.
	Rest time.Time
}
