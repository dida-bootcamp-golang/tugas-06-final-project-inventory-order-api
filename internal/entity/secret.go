package entity

import (
	"fmt"
	"log/slog"
)

// Secret holds sensitive text such as password hashes and tokens. It renders as [REDACTED]
// through fmt (every verb), encoding/json and log/slog, which covers the common accidental leaks.
// It is NOT a guarantee: string(s), reflection, or Reveal() still expose the value, so the
// rule "never pass credentials to logs or response DTOs" remains in force.
type Secret string

const redacted = "[REDACTED]"

// Reveal returns the raw value. Call it only where the value is actually needed
// (bcrypt compare, writing the Redis session, returning a freshly issued token).
func (s Secret) Reveal() string { return string(s) }

func (Secret) String() string               { return redacted }
func (Secret) GoString() string             { return redacted }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }
func (Secret) LogValue() slog.Value         { return slog.StringValue(redacted) }

// Format covers verbs such as %d or %x that would otherwise bypass String().
func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }
