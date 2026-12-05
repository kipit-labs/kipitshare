// Package ids makes ids: ULIDs for rows, random secrets for links and tokens.
package ids

import (
	"crypto/rand"
	"encoding/base64"

	"github.com/oklog/ulid/v2"
)

// New is a ULID: sortable by time, for rows.
func New() string {
	return ulid.Make().String()
}

// Secret is n random bytes, base64url without padding: a share id (16 bytes, 22 characters) or a token.
func Secret(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never fails
	return base64.RawURLEncoding.EncodeToString(b)
}
