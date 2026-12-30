package main

import (
	"testing"
	"time"
)

func TestBadges(t *testing.T) {
	b := &badges{Tags: standardBadges(), Old: []string{"§"}}
	for raw, want := range map[string]string{"[Admin] Falco": "Falco", "[mod] [VIP]  Bob": "Bob", "§ Eve": "Eve", "[Admin]": "[Admin]", "Admin": "Admin", "[CZ] Jan": "[CZ] Jan", "Ž": "Ž"} {
		if got := b.bare(raw); got != want {
			t.Errorf("%q: %q", raw, got)
		}
	}
	for _, tag := range []string{"[Admin]", "©", "«Šéf»", "[+]"} {
		if !validTag.MatchString(tag) {
			t.Error(tag)
		}
	}
	for _, tag := range []string{"Bob", "★", "[a b]", `["]`, `[\]`, "[1234567890123]", ""} {
		if validTag.MatchString(tag) {
			t.Errorf("%q was accepted", tag)
		}
	}
}

func TestRenamesEnd(t *testing.T) {
	r, n, now := renamed{}, 0, time.Now()
	for i := range 100 {
		if r.may(7, now.Add(time.Duration(i)*time.Second)) {
			n++
		}
	}
	if n != renamesAtMost || !r.may(7, now.Add(time.Hour)) {
		t.Error(n)
	}
}
