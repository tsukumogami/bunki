//go:build !race

package main

// raceDetector is true when the tests run under the race detector, which
// slows reading enough that a timing check says nothing about the core.
const raceDetector = false
