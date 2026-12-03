package profile

import (
	"encoding/json"
	"testing"
)

func TestParseVisibility(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want visibilityConfig
	}{
		{
			name: "column default shows badges",
			raw:  `{"jobs":true,"certifications":true,"skills":true,"wins":false,"badges":true}`,
			want: visibilityConfig{Jobs: true, Certifications: true, Skills: true, Badges: true},
		},
		{
			name: "badges turned off",
			raw:  `{"jobs":true,"certifications":true,"skills":true,"wins":true,"badges":false}`,
			want: visibilityConfig{Jobs: true, Certifications: true, Skills: true, Wins: true},
		},
		{
			name: "missing badges key hides them like any other section",
			raw:  `{"jobs":true}`,
			want: visibilityConfig{Jobs: true},
		},
		{name: "empty input hides everything", raw: ``, want: visibilityConfig{}},
		{name: "malformed JSON hides everything", raw: `{"badges":`, want: visibilityConfig{}},
		{name: "wrong type hides everything", raw: `{"badges":"yes"}`, want: visibilityConfig{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseVisibility(json.RawMessage(tt.raw)); got != tt.want {
				t.Errorf("parseVisibility(%s) = %+v, want %+v", tt.raw, got, tt.want)
			}
		})
	}
}
