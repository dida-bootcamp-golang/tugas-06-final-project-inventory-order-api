package entity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const raw = "$2a$12$super.secret.hash"

func TestSecretIsRedactedInCommonOutputs(t *testing.T) {
	s := Secret(raw)
	if s.Reveal() != raw {
		t.Fatal("Reveal must return the raw value")
	}

	type holder struct{ Hash Secret }
	h := holder{s}
	jsonOut, _ := json.Marshal(h)
	var jsonLog, textLog bytes.Buffer
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("x", "hash", s, "holder", h, "ptr", &h)
	slog.New(slog.NewTextHandler(&textLog, nil)).Info("x", "hash", s, "holder", h)

	outputs := map[string]string{
		"json":      string(jsonOut),
		"slog json": jsonLog.String(),
		"slog text": textLog.String(),
		"errorf":    fmt.Errorf("compare %v: %w", s, errors.New("x")).Error(),
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%10s"} {
		outputs["fmt "+verb] = fmt.Sprintf(verb, s)
		outputs["fmt struct "+verb] = fmt.Sprintf(verb, h)
		outputs["fmt pointer "+verb] = fmt.Sprintf(verb, &h)
	}
	hexRaw := fmt.Sprintf("%x", raw)
	for name, out := range outputs {
		if strings.Contains(out, "super.secret") || strings.Contains(out, hexRaw) {
			t.Errorf("%s leaked the value: %s", name, out)
		}
		if !strings.Contains(out, "[REDACTED]") {
			t.Errorf("%s did not redact: %s", name, out)
		}
	}
}

// Documents the limit of redaction: explicit conversion still exposes the value.
func TestSecretIsNotEncryption(t *testing.T) {
	if string(Secret(raw)) != raw {
		t.Fatal("conversion is expected to return the raw value; never convert secrets for logging")
	}
}

func TestCredentialEntitiesRefuseJSON(t *testing.T) {
	for name, v := range map[string]any{
		"AuthUser":         AuthUser{User: User{ID: 1}, PasswordHash: raw},
		"*AuthUser":        &AuthUser{PasswordHash: raw},
		"Session":          Session{UserID: 1, Token: "jwt"},
		"nested in map":    map[string]any{"session": Session{Token: "jwt"}},
		"nested in struct": struct{ U AuthUser }{AuthUser{PasswordHash: raw}},
	} {
		if _, err := json.Marshal(v); !errors.Is(err, ErrNotSerializable) {
			t.Errorf("%s: json.Marshal err = %v, want ErrNotSerializable", name, err)
		}
	}
	// The safe projection still serializes.
	if _, err := json.Marshal(AuthUser{User: User{ID: 1}}.User); err != nil {
		t.Errorf("User must serialize: %v", err)
	}
}
