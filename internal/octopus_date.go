package internal

import "regexp"

// OctopusDate matches the texts that Octopus reads as a date while it reads the JSON of an
// account. It stores 2024-01-01T00:00:00Z as 01/01/2024 00:00:00, in any text of the account.
var OctopusDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?([Zz]|[+-]\d{2}(:?\d{2})?)?|/Date\([+-]?\d+([+-]\d+)?\)/)$`)
