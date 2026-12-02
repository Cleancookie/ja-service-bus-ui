package audit

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// cursor is where the next page starts: a month partition and, within it, the
// Cosmos continuation token. It is opaque to the frontend.
type cursor struct {
	Month string `json:"m"`
	Token string `json:"t,omitempty"`
}

func (c cursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursor, error) {
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return c, fmt.Errorf("bad history cursor: %w", err)
	}
	if err := json.Unmarshal(b, &c); err != nil || c.Month == "" {
		return cursor{}, fmt.Errorf("bad history cursor")
	}
	return c, nil
}
