package wa

import "testing"

func TestRerequestFromPhone(t *testing.T) {
	for v, want := range map[string]bool{"": true, "1": true, "true": true, "0": false, "false": false, " Off ": false, "no": false} {
		t.Setenv("WACLI_REREQUEST_FROM_PHONE", v)
		if got := RerequestFromPhone(); got != want {
			t.Errorf("%q: got %v, want %v", v, got, want)
		}
	}
}

func TestAppStateRecoveryFromPhone(t *testing.T) {
	for v, want := range map[string]bool{"": true, "1": true, "on": true, "0": false, "FALSE": false, " off ": false, "no": false} {
		t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", v)
		if got := AppStateRecoveryFromPhone(); got != want {
			t.Errorf("%q: got %v, want %v", v, got, want)
		}
	}
}

func TestRequestAppStateRecoveryRefusesWhenOff(t *testing.T) {
	t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", "0")
	var c Client
	if _, err := c.RequestAppStateRecovery(t.Context(), "regular_low"); err != ErrAppStateRecoveryFromPhoneOff {
		t.Fatalf("err = %v, want ErrAppStateRecoveryFromPhoneOff", err)
	}
}
