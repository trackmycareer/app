package win

import (
	"encoding/json"
	"testing"
)

func TestUpdateRequestTriState(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantErr      bool
		wantJobSet   bool
		wantJob      *string
		wantMinorSet bool
		wantMinor    *int64
	}{
		{
			name: "absent keys are unset",
			body: `{"title":"x"}`,
		},
		{
			name:         "explicit nulls are set and empty",
			body:         `{"job_id":null,"saving_minor":null}`,
			wantJobSet:   true,
			wantMinorSet: true,
		},
		{
			name:         "values are set",
			body:         `{"job_id":"7f2c1a4e-2b1d-4c43-9d8a-0f6f3d1b2c3d","saving_minor":1200000}`,
			wantJobSet:   true,
			wantJob:      strptr("7f2c1a4e-2b1d-4c43-9d8a-0f6f3d1b2c3d"),
			wantMinorSet: true,
			wantMinor:    i64ptr(1200000),
		},
		{
			name:       "empty string job is set",
			body:       `{"job_id":""}`,
			wantJobSet: true,
			wantJob:    strptr(""),
		},
		{
			name:         "zero amount is a value, not absent",
			body:         `{"saving_minor":0}`,
			wantMinorSet: true,
			wantMinor:    i64ptr(0),
		},
		{
			name:    "string amount is invalid",
			body:    `{"saving_minor":"12"}`,
			wantErr: true,
		},
		{
			name:    "fractional amount is invalid",
			body:    `{"saving_minor":12.5}`,
			wantErr: true,
		},
		{
			name:    "numeric job id is invalid",
			body:    `{"job_id":42}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req updateWinRequest
			err := json.Unmarshal([]byte(tt.body), &req)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if req.JobID.Set != tt.wantJobSet {
				t.Errorf("job_id set = %v, want %v", req.JobID.Set, tt.wantJobSet)
			}
			if derefStr(req.JobID.Value) != derefStr(tt.wantJob) {
				t.Errorf("job_id = %s, want %s", derefStr(req.JobID.Value), derefStr(tt.wantJob))
			}
			if req.SavingMinor.Set != tt.wantMinorSet {
				t.Errorf("saving_minor set = %v, want %v", req.SavingMinor.Set, tt.wantMinorSet)
			}
			if derefI64(req.SavingMinor.Value) != derefI64(tt.wantMinor) {
				t.Errorf("saving_minor = %s, want %s", derefI64(req.SavingMinor.Value), derefI64(tt.wantMinor))
			}
		})
	}
}

func TestParseOptionalUUID(t *testing.T) {
	const valid = "7f2c1a4e-2b1d-4c43-9d8a-0f6f3d1b2c3d"
	tests := []struct {
		name    string
		in      *string
		wantNil bool
		wantErr bool
	}{
		{name: "nil means no role", in: nil, wantNil: true},
		{name: "empty means no role", in: strptr(""), wantNil: true},
		{name: "whitespace means no role", in: strptr("  "), wantNil: true},
		{name: "valid id", in: strptr(valid)},
		{name: "padded valid id", in: strptr(" " + valid + " ")},
		{name: "malformed id", in: strptr("not-a-uuid"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOptionalUUID(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantNil {
				if got != nil {
					t.Errorf("got %v, want nil", got)
				}
				return
			}
			if got == nil || got.String() != valid {
				t.Errorf("got %v, want %s", got, valid)
			}
		})
	}
}

// The response contract requires every new key to be present, null when unset.
func TestWinJSONEmitsNulls(t *testing.T) {
	b, err := json.Marshal(Win{Category: "general"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"job_id", "job", "saving_minor", "saving_currency", "saving_period"} {
		v, ok := m[key]
		if !ok {
			t.Errorf("key %q missing", key)
			continue
		}
		if string(v) != "null" {
			t.Errorf("key %q = %s, want null", key, v)
		}
	}
}
