package api

import "time"

// SetNow gives s the clock now, for the tests in package api_test, which
// use core/tools/fixture and so can't be in this package. Call it before any
// request is served.
func SetNow(s *Server, now func() time.Time) { s.now = now }
