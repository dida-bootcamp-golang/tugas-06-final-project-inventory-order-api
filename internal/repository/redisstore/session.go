// Package redisstore keeps the single active session per user in Redis (key auth:session:{user_id}).
// Writes and deletes that depend on the current value run as Lua scripts, so they are atomic.
package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"inventory-order-api/internal/entity"
)

// ErrSessionCorrupt means the stored value cannot be trusted. It wraps entity.ErrNotFound so the
// usecase (which must not import this package) handles it exactly like "no valid session".
var ErrSessionCorrupt = fmt.Errorf("stored session is corrupt: %w", entity.ErrNotFound)

// sessionRecord is the storage format, like a GORM model for PostgreSQL. entity.Session has no json tags
// and refuses JSON marshalling, so the mapping below is the only way a session reaches Redis.
type sessionRecord struct {
	JTI             string    `json:"jti"`
	Token           string    `json:"token"`
	SecurityVersion int64     `json:"security_version"`
	Roles           []string  `json:"roles"`
	Permissions     []string  `json:"permissions"`
	IssuedAt        time.Time `json:"issued_at"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// Writes ARGV[1] unless the stored session has a higher security_version (race R5).
// A stored value that is not valid JSON or has no version is overwritten.
// KEYS[1]=key ARGV[1]=payload ARGV[2]=security_version ARGV[3]=ttl in ms
var saveIfNotOlder = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur then
  local ok, data = pcall(cjson.decode, cur)
  if ok and type(data) == 'table' then
    local stored = tonumber(data.security_version)
    if stored and stored > tonumber(ARGV[2]) then return 0 end
  end
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[3])
return 1`)

// Deletes the key only if it still belongs to the given jti (races R2, R8).
// KEYS[1]=key ARGV[1]=jti
var deleteIfJTI = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return 0 end
local ok, data = pcall(cjson.decode, cur)
if ok and type(data) == 'table' and data.jti == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0`)

type SessionStore struct{ rdb *redis.Client }

func NewSessionStore(rdb *redis.Client) *SessionStore { return &SessionStore{rdb: rdb} }

func key(userID int64) string { return "auth:session:" + strconv.FormatInt(userID, 10) }

// SaveIfNotOlder stores s for ttl. saved=false means a session with a newer security version exists.
// Errors never include the payload: it contains the JWT.
func (s *SessionStore) SaveIfNotOlder(ctx context.Context, sess entity.Session, ttl time.Duration) (bool, error) {
	if sess.UserID < 1 || sess.JTI == "" || sess.Token.Reveal() == "" || sess.SecurityVersion < 1 {
		return false, errors.New("session store: incomplete session")
	}
	ms := ttl.Milliseconds()
	if ms < 1 {
		return false, errors.New("session store: ttl must be positive")
	}
	payload, err := json.Marshal(sessionRecord{
		JTI:             sess.JTI,
		Token:           sess.Token.Reveal(),
		SecurityVersion: sess.SecurityVersion,
		Roles:           sess.Roles,
		Permissions:     sess.Permissions,
		IssuedAt:        sess.IssuedAt.UTC(),
		ExpiresAt:       sess.ExpiresAt.UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("session store: encode: %w", err)
	}
	n, err := saveIfNotOlder.Run(ctx, s.rdb, []string{key(sess.UserID)}, payload, sess.SecurityVersion, ms).Int()
	if err != nil {
		return false, fmt.Errorf("session store: save: %w", err)
	}
	return n == 1, nil
}

// Get returns entity.ErrNotFound when there is no session and ErrSessionCorrupt when it cannot be decoded.
func (s *SessionStore) Get(ctx context.Context, userID int64) (entity.Session, error) {
	raw, err := s.rdb.Get(ctx, key(userID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return entity.Session{}, entity.ErrNotFound
	}
	if err != nil {
		return entity.Session{}, fmt.Errorf("session store: get: %w", err)
	}
	var rec sessionRecord
	if err := json.Unmarshal(raw, &rec); err != nil || rec.JTI == "" || rec.Token == "" || rec.SecurityVersion < 1 {
		return entity.Session{}, ErrSessionCorrupt // deliberately without the decode error: it could quote the payload
	}
	return entity.Session{
		UserID:          userID,
		JTI:             rec.JTI,
		Token:           entity.Secret(rec.Token),
		SecurityVersion: rec.SecurityVersion,
		Roles:           rec.Roles,
		Permissions:     rec.Permissions,
		IssuedAt:        rec.IssuedAt,
		ExpiresAt:       rec.ExpiresAt,
	}, nil
}

// DeleteIfJTI removes the session only if it belongs to jti; deleted=false otherwise.
func (s *SessionStore) DeleteIfJTI(ctx context.Context, userID int64, jti string) (bool, error) {
	n, err := deleteIfJTI.Run(ctx, s.rdb, []string{key(userID)}, jti).Int()
	if err != nil {
		return false, fmt.Errorf("session store: delete: %w", err)
	}
	return n == 1, nil
}

// Revoke deletes the sessions of the given users (after a password, status or role change).
// It is a best-effort cleanup: the security_version check rejects those sessions even if this fails.
func (s *SessionStore) Revoke(ctx context.Context, userIDs ...int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	keys := make([]string, len(userIDs))
	for i, id := range userIDs {
		keys[i] = key(id)
	}
	if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("session store: revoke: %w", err)
	}
	return nil
}
