package octopusdeploy

import "testing"

func TestValidPollingSubscriptionID(t *testing.T) {
	for _, id := range []string{
		"ABCDEFGHJKLMNPQRST", "ABCDEFGHJKLMNPQRSTUVWXYZ23456789", "poll://ABCDEFGHJKLMNPQRSTUV/",
		"abcdefghijklmnopqrst", "ABCDEFGHIJKLMNOPQRS0", "ABCDEFGHIJKLMNOPQRSI",
	} {
		if validPollingSubscriptionID(id) {
			t.Errorf("validPollingSubscriptionID(%q) = true, want false", id)
		}
	}
	if !validPollingSubscriptionID("ABCDEFGHJKLMNPQRSTUV") {
		t.Errorf("validPollingSubscriptionID(%q) = false, want true", "ABCDEFGHJKLMNPQRSTUV")
	}
	if pollingURIFor("ABCDEFGHJKLMNPQRSTUV") != "poll://ABCDEFGHJKLMNPQRSTUV/" {
		t.Errorf("pollingURIFor = %q", pollingURIFor("ABCDEFGHJKLMNPQRSTUV"))
	}
}
