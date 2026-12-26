//go:build !race

package watch

// raceDetector is true when the tests run under the race detector, which takes
// many times the processor time the looks do.
const raceDetector = false
