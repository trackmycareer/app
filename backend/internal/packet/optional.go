package packet

import "encoding/json"

// optional distinguishes an absent JSON key from an explicit null, which a
// plain pointer cannot. It mirrors the win package's type rather than
// importing it, to keep the packages independent.
type optional[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON is only invoked when the key is present, so reaching it at all
// is what marks the field as set.
func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
