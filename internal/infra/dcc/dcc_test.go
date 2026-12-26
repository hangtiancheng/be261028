package dcc

import "testing"

// TestIsCutRangeBoundaries verifies that 0 admits nobody and 100 admits everyone.
func TestIsCutRangeBoundaries(t *testing.T) {
	users := []string{"u1", "yukino", "u2", "yukino01", "u3", "test", "u4"}

	// cutRange=0 must reject every user.
	d := New("", map[string]string{KeyCutRange: "0"})
	for _, u := range users {
		if d.IsCutRange(u) {
			t.Errorf("cutRange=0 admitted %s, want reject", u)
		}
	}

	// cutRange=100 must admit every user.
	d = New("", map[string]string{KeyCutRange: "100"})
	for _, u := range users {
		if !d.IsCutRange(u) {
			t.Errorf("cutRange=100 rejected %s, want admit", u)
		}
	}

	// A nonnumeric value uses the default of 100.
	d = New("", map[string]string{KeyCutRange: "abc"})
	for _, u := range users {
		if !d.IsCutRange(u) {
			t.Errorf("cutRange=abc rejected %s, want admit", u)
		}
	}
}

// TestIsCutRangePartial verifies an intermediate percentage admits a strict
// subset (never everyone, never no-one across a spread of user ids).
func TestIsCutRangePartial(t *testing.T) {
	d := New("", map[string]string{KeyCutRange: "50"})
	admitted, total := 0, 200
	for i := 0; i < total; i++ {
		if d.IsCutRange(userIdOf(i)) {
			admitted++
		}
	}
	if admitted == 0 || admitted == total {
		t.Fatalf("cutRange=50 admitted %d/%d, want a strict subset", admitted, total)
	}
}

func TestIsSCBlackIntercept(t *testing.T) {
	d := New("", nil) // default blacklist: s02c02
	if !d.IsSCBlackIntercept("s02", "c02") {
		t.Error("s02c02 should be intercepted by default")
	}
	if d.IsSCBlackIntercept("s01", "c01") {
		t.Error("s01c01 should not be intercepted")
	}
	d.Update(KeySCBlacklist, "s01c01,s03c03")
	if d.IsSCBlackIntercept("s02", "c02") {
		t.Error("s02c02 should not be intercepted after update")
	}
	if !d.IsSCBlackIntercept("s03", "c03") {
		t.Error("s03c03 should be intercepted after update")
	}
}

func TestDefaultsAndOverrides(t *testing.T) {
	d := New("", map[string]string{KeyDowngradeSwitch: "1"})
	if !d.IsDowngradeSwitch() {
		t.Error("downgradeSwitch=1 should be on")
	}
	// Cache reads are enabled by default.
	if !d.IsCacheOpenSwitch() {
		t.Error("default cacheSwitch should be open")
	}
	d.Update(KeyCacheSwitch, "1")
	if d.IsCacheOpenSwitch() {
		t.Error("cacheSwitch=1 should close the cache")
	}
}

func userIdOf(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "user-0"
	}
	var buf []byte
	for n := i; n > 0; n /= 10 {
		buf = append([]byte{digits[n%10]}, buf...)
	}
	return "user-" + string(buf)
}

func TestValidateOverrides(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		want       bool
	}{
		{KeyDowngradeSwitch, "1", true}, {KeyDowngradeSwitch, "on", false}, {KeyCacheSwitch, "", false},
		{KeyCutRange, "0", true}, {KeyCutRange, "100", true}, {KeyCutRange, "101", false}, {KeyCutRange, "-1", false}, {KeyCutRange, "1e2", false},
		{KeySCBlacklist, "", true}, {KeySCBlacklist, "a,b", true}, {KeySCBlacklist, "a,,b", false}, {"unknown", "1", false},
	} {
		if Valid(tc.key, tc.value) != tc.want {
			t.Errorf("%s=%q", tc.key, tc.value)
		}
	}
}
