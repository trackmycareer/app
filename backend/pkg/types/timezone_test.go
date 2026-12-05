package types

import (
	"strings"
	"testing"
	"time"
)

func TestValidateTimezone(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"london", "Europe/London", false},
		{"utc", "UTC", false},
		{"three part", "America/Argentina/Buenos_Aires", false},
		{"etc offset", "Etc/GMT+5", false},
		{"kathmandu", "Asia/Kathmandu", false},
		{"empty", "", true},
		{"local is refused", "Local", true},
		{"unknown zone", "Mars/Olympus_Mons", true},
		{"parent traversal", "../etc/passwd", true},
		{"dot dot segment", "Europe/../London", true},
		{"absolute path", "/etc/localtime", true},
		{"trailing slash", "Europe/", true},
		{"space", "Europe/ London", true},
		{"newline", "Europe/London\n", true},
		{"too long", strings.Repeat("A", 65), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := ValidateTimezone(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ValidateTimezone(%q) = %v, want error", tt.in, loc)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateTimezone(%q): %v", tt.in, err)
			}
			if loc == nil {
				t.Fatal("nil location")
			}
		})
	}
}

func TestLocationOrUTC(t *testing.T) {
	bad := "Nowhere/Land"
	good := "Europe/Paris"
	if LocationOrUTC(nil) != time.UTC {
		t.Error("nil should fall back to UTC")
	}
	if LocationOrUTC(&bad) != time.UTC {
		t.Error("an unknown zone should fall back to UTC")
	}
	if got := LocationOrUTC(&good).String(); got != good {
		t.Errorf("got %s, want %s", got, good)
	}
}

func TestDateIn(t *testing.T) {
	auckland, _ := time.LoadLocation("Pacific/Auckland")
	la, _ := time.LoadLocation("America/Los_Angeles")
	instant := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"utc", time.UTC, "2026-12-04"},
		{"ahead of utc crosses midnight", auckland, "2026-12-05"},
		{"behind utc", la, "2026-12-04"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DateIn(instant, tt.loc)
			if got.String() != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if got.Location() != time.UTC {
				t.Errorf("date not at UTC midnight: %v", got.Time)
			}
		})
	}
}
