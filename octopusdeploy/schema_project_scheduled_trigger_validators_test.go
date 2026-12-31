package octopusdeploy

import "testing"

func TestScheduledTriggerCronValidator(t *testing.T) {
	for _, ok := range []string{"0 0 6 * * MON-FRI", "0 0 6 * * 1-5", "0 0 6 * * mon-fri", "0 0 6 * * MON-FRI 2027", "*/15 * * * *", "0 0 * * *"} {
		if _, errs := validateScheduledTriggerCron(ok, "cron_expression"); len(errs) != 0 {
			t.Errorf("expected %q to be accepted, got %v", ok, errs)
		}
	}
	for _, bad := range []string{"", "not-a-cron", "0 0 6 * * MON-FRI extra junk", "0 0 30 2 *", "0 0 31 2 *", "99 * * * *", "* * * * * /0", "*/0 * * * *", "0 0 6 * * MON-FRI/2", " 0 0 6 * * MON-FRI", "0  0 6 * * MON-FRI"} {
		if _, errs := validateScheduledTriggerCron(bad, "cron_expression"); len(errs) == 0 {
			t.Errorf("expected %q to be refused", bad)
		}
	}
}

func TestScheduledTriggerTimezoneValidator(t *testing.T) {
	for _, ok := range []string{"UTC", "America/New_York", "Australia/Sydney"} {
		if _, errs := validateScheduledTriggerTimezone(ok, "timezone"); len(errs) != 0 {
			t.Errorf("expected %q to be accepted, got %v", ok, errs)
		}
	}
	for _, bad := range []string{"", "Not/AZone", " UTC", "UTC ", "Mars/Phobos", "Local"} {
		if _, errs := validateScheduledTriggerTimezone(bad, "timezone"); len(errs) == 0 {
			t.Errorf("expected %q to be refused", bad)
		}
	}
}

func TestScheduledTriggerOrdinalValidator(t *testing.T) {
	for _, ok := range []string{"", "1", "31", "L", "l"} {
		if _, errs := validateScheduledTriggerOrdinal(31)(ok, "date_of_month"); len(errs) != 0 {
			t.Errorf("expected date_of_month %q to be accepted, got %v", ok, errs)
		}
	}
	for _, bad := range []string{"0", "32", "15x", " 15", "-1"} {
		if _, errs := validateScheduledTriggerOrdinal(31)(bad, "date_of_month"); len(errs) == 0 {
			t.Errorf("expected date_of_month %q to be refused", bad)
		}
	}
	for _, bad := range []string{"0", "5", "9", "Lx"} {
		if _, errs := validateScheduledTriggerOrdinal(4)(bad, "day_number_of_month"); len(errs) == 0 {
			t.Errorf("expected day_number_of_month %q to be refused", bad)
		}
	}
}

func TestDedupeTriggerIDs(t *testing.T) {
	if got := dedupeTriggerIDs([]string{"Tenants-1", "tenants-1", "Tenants-2"}); len(got) != 2 || got[0] != "Tenants-1" || got[1] != "Tenants-2" {
		t.Errorf("dedupeTriggerIDs did not keep first spelling: %v", got)
	}
}
