package auth

import (
	"strings"
	"testing"
	"time"
)

func TestValidateSetup(t *testing.T) {
	valid := "A-unique-password-123"
	for _, tc := range []struct {
		name, user, password, confirmation string
		valid                              bool
	}{
		{"Admin", "admin.mk", valid, valid, true},
		{"Admin", "admin", "abcdef", "abcdef", true},
		{"", "admin", valid, valid, false},
		{"Admin", "ad", valid, valid, false},
		{"Admin", "admin user", valid, valid, false},
		{"Admin", "admin", "short", "short", false},
		{"Admin", "admin", strings.Repeat("a", 73), strings.Repeat("a", 73), false},
		{"Admin", "admin", valid, valid + "x", false},
	} {
		if err := ValidateSetup(tc.name, tc.user, tc.password, tc.confirmation); (err == nil) != tc.valid {
			t.Errorf("validation user %q: %v", tc.user, err)
		}
	}
}

func TestLoginLimiter(t *testing.T) {
	l := limiter{entries: map[string]attempt{}}
	for n := 0; n < 5; n++ {
		if !l.allow("client") {
			t.Fatal("blocked too early")
		}
	}
	if l.allow("client") {
		t.Fatal("sixth attempt allowed")
	}
	if !l.allow("other") {
		t.Fatal("other client blocked")
	}
	l.clear("client")
	if !l.allow("client") {
		t.Fatal("clear did not reset attempts")
	}
	l.entries["client"] = attempt{Count: 5, Until: time.Now().Add(-time.Second)}
	if !l.allow("client") {
		t.Fatal("expired limit not reset")
	}
}
