package models

import "testing"

func TestWeekOfSendingRatesGuardZeroDivision(t *testing.T) {
	zero := WeekOfSending{Sent: 0, Bounced: 3, Complained: 1}
	if got := zero.BounceRate(); got != 0 {
		t.Errorf("zero.BounceRate() = %v, want 0", got)
	}
	if got := zero.ComplaintRate(); got != 0 {
		t.Errorf("zero.ComplaintRate() = %v, want 0", got)
	}

	week := WeekOfSending{Sent: 200, Bounced: 10, Complained: 2}
	if got := week.BounceRate(); got != 0.05 {
		t.Errorf("week.BounceRate() = %v, want 0.05", got)
	}
	if got := week.ComplaintRate(); got != 0.01 {
		t.Errorf("week.ComplaintRate() = %v, want 0.01", got)
	}
}

func TestCredentialModeAllowed(t *testing.T) {
	if !AssumeRole.Allowed(true, true, false) || AssumeRole.Allowed(false, false, true) {
		t.Error("AssumeRole should depend solely on workload availability")
	}
	if !Workload.Allowed(true, false, false) || Workload.Allowed(true, true, true) || Workload.Allowed(false, false, true) {
		t.Error("Workload should require workload availability and non-SaaS")
	}
	if !StaticKeys.Allowed(false, true, true) || StaticKeys.Allowed(true, false, false) {
		t.Error("StaticKeys should depend solely on allowStaticKeys")
	}
}
