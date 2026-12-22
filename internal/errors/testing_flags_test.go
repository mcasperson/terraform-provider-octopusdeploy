package errors

import "flag"

// The acceptance test command passes -createSharedContainer to every package it
// tests, and a test binary rejects a flag it does not define. This package has
// no acceptance tests, so the flag is only declared.
var _ = flag.Bool("createSharedContainer", false, "Set to true to run integration tests in containers")
