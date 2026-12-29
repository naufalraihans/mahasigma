package session

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewManager(pool *pgxpool.Pool, secret []byte, secure bool) (*scs.SessionManager, func(), error) {
	store := pgxstore.NewWithConfig(pool, pgxstore.Config{CleanUpInterval: 5 * time.Minute, TableName: "scs_sessions"})
	sessions := scs.New()
	sessions.Store = store
	sessions.HashTokenInStore = true
	sessions.Cookie.Name = "mahasigma_session"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.SameSite = http.SameSiteLaxMode
	sessions.Cookie.Path = "/"
	sessions.Cookie.Secure = secure
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		store.StopCleanup()
		return nil, nil, errors.New("configure session encryption")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		store.StopCleanup()
		return nil, nil, errors.New("configure session encryption")
	}
	sessions.Codec = encryptedCodec{aead: gcm, codec: scs.GobCodec{}}
	return sessions, store.StopCleanup, nil
}

type encryptedCodec struct {
	aead  cipher.AEAD
	codec scs.Codec
}

// scs exposes a Codec interface but no built-in encryption setting. This codec
// encrypts the default gob payload with SESSION_SECRET before pgxstore persists it.
func (c encryptedCodec) Encode(deadline time.Time, values map[string]interface{}) ([]byte, error) {
	plain, err := c.codec.Encode(deadline, values)
	if err != nil {
		return nil, errors.New("encode session data")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, errors.New("encode session data")
	}
	return c.aead.Seal(nonce, nonce, plain, nil), nil
}

func (c encryptedCodec) Decode(data []byte) (time.Time, map[string]interface{}, error) {
	if len(data) < c.aead.NonceSize() {
		return time.Time{}, nil, errors.New("decode session data")
	}
	nonce := data[:c.aead.NonceSize()]
	plain, err := c.aead.Open(nil, nonce, data[c.aead.NonceSize():], nil)
	if err != nil {
		return time.Time{}, nil, errors.New("decode session data")
	}
	deadline, values, err := c.codec.Decode(plain)
	if err != nil {
		return time.Time{}, nil, errors.New("decode session data")
	}
	return deadline, values, nil
}
