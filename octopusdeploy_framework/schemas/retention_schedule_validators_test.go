package schemas

import "testing"

// The expressions below were probed against a live Octopus Server
// (2027.0.13669): every "valid" one was stored (some in a canonical
// spelling), and every "invalid" one was refused with a 500.
func TestRetentionCronProblem(t *testing.T) {
	valid := []string{
		"0 2 * * *", "0 */4 * * *", "* * * * *", "*/5 * * * *",
		"0 2 * * 1", "0 2 * * 7", "0 2 * * 0", "0 2 * * MON", "0 2 * * mon",
		"0 2 * * MONDAY-FRIDAY", "0 2 * JAN *", "0 2 * JANUARY *",
		"0 2 * * 1-5", "0 2 * * 1,3", "0 2 * * 1/2", "0 2 * * */2",
		"1/5 * * * *", "1-5/2 * * * *", "0 2 1-31 * *", "0 2 31 4 *",
		"30 4 12 * * *", "0 0 12 1 1 *", "0 0 0 * * * 2027",
		"0 0 0 * * * 2027-2028", "0 0 0 * * * *", "0 0 0 * * * */2",
		"0 2 * * 5-1", "0 2 * * 7-0", "0 2 * * 1-7",
		"0 2 * * */7", "0 2 * * 1-5,7",
	}
	for _, expression := range valid {
		if problem := retentionCronProblem(expression); problem != "" {
			t.Errorf("%q should be valid, got %q", expression, problem)
		}
	}

	invalid := []string{
		"", " ", " 0 2 * * * ", "0  2 * * *", "0\t2\t*\t*\t*",
		"0 2 * *", "0 2 * * * * * *", "@daily", "x",
		"0 2 * * 8", "0 24 * * *", "60 * * * *", "-1 * * * *",
		"0 2 32 * *", "0 2 * 13 *", "0 2 * * * extra",
		"*/0 * * * *", "*/100 * * * *", "0 2 * * 1/0", "0 2 * * 1-3/0",
		"0 2 * * 1-", "0 2 * * -1", "0 2 * * ,", "0 2 * * 1,,3",
		"0 2 * * FOO", "0 2 * FOO *", "0 2 * * *x", "1x 2 * * *",
		"0 0 0 * * * 0", "0 0 0 * * * 10000", "60 * * * * *",
		"0 60 * * * *", "0 0 24 * * *", "0 2 * * 1-5/2", "0 2 * * 1-7/7", "0 2 * JAN-DEC/2 *",
		"0 2 30 2 *", "0 2 31 2 *", "0 2 30-31 2 *", "0 2 30 FEB *",
		"99999999999999999999 * * * *", "0 2 * * 1-7/8",
	}
	for _, expression := range invalid {
		if problem := retentionCronProblem(expression); problem == "" {
			t.Errorf("%q should be refused", expression)
		}
	}
}

func TestRetentionCronNormalizeKey(t *testing.T) {
	equivalent := [][2]string{
		{"0 2 * * 1", "0 2 * * Mon"}, {"0 2 * * 7", "0 2 * * Sun"},
		{"0 2 * * 0", "0 2 * * sun"}, {"0 2 * * MON", "0 2 * * Mon"},
		{"0 2 * * MONDAY", "0 2 * * Mon"}, {"0 2 * JAN *", "0 2 * Jan *"},
		{"0 2 * JANUARY *", "0 2 * Jan *"}, {"0 2 * * 1-5", "0 2 * * Mon-Fri"},
		{"0 2 * * 1-5/2", "0 2 * * Mon-Fri"}, {"0 2 * * 0/2", "0 2 * * */2"},
		{"0  2 * * *", "0 2 * * *"}, {" 0 2 * * * ", "0 2 * * *"},
		{"0 2 * * 1,3", "0 2 * * Mon,Wed"}, {"0 2 * * 1-5", "0 2 * * Mon-Fri"},
	}
	for _, pair := range equivalent {
		if retentionCronNormalizeKey(pair[0]) != retentionCronNormalizeKey(pair[1]) {
			t.Errorf("%q and %q should normalise alike: %q vs %q",
				pair[0], pair[1], retentionCronNormalizeKey(pair[0]), retentionCronNormalizeKey(pair[1]))
		}
	}
	// Different schedules must not normalise alike.
	if retentionCronNormalizeKey("0 2 * * 1") == retentionCronNormalizeKey("0 2 * * 2") {
		t.Error("Monday and Tuesday must not normalise alike")
	}
	if retentionCronNormalizeKey("*/5 * * * *") == retentionCronNormalizeKey("*/6 * * * *") {
		t.Error("different steps must not normalise alike")
	}
	if retentionCronNormalizeKey("0 2 * * *") == retentionCronNormalizeKey("0 3 * * *") {
		t.Error("different hours must not normalise alike")
	}
}
