package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"sync"
	"testing"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
)

// memUsers is an in-memory UserRepository with the same error contract as SQLite.
type memUsers struct {
	mu     sync.Mutex
	byMail map[string]User
	hashes map[string]string
}

func newMemUsers() *memUsers {
	return &memUsers{byMail: map[string]User{}, hashes: map[string]string{}}
}

func (m *memUsers) Create(_ context.Context, u User, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byMail[u.Email]; ok {
		return apperr.New(apperr.Conflict, "email is already registered")
	}
	m.byMail[u.Email], m.hashes[u.Email] = u, hash
	return nil
}

func (m *memUsers) ByEmail(_ context.Context, email string) (User, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byMail[email]
	if !ok {
		return User{}, "", apperr.New(apperr.NotFound, "user not found")
	}
	return u, m.hashes[email], nil
}

func (m *memUsers) ByID(_ context.Context, id string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.byMail {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, apperr.New(apperr.NotFound, "user not found")
}

// memTokens is an in-memory TokenStore + authn.Denylist (TTLs are not simulated).
type memTokens struct {
	mu      sync.Mutex
	refresh map[string]string
	denied  map[string]bool
	fails   map[string]int64
}

func newMemTokens() *memTokens {
	return &memTokens{refresh: map[string]string{}, denied: map[string]bool{}, fails: map[string]int64{}}
}

func (m *memTokens) SaveRefresh(_ context.Context, token, userID string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refresh[token] = userID
	return nil
}

func (m *memTokens) ConsumeRefresh(_ context.Context, token string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.refresh[token]
	delete(m.refresh, token)
	return id, nil
}

func (m *memTokens) RevokeRefresh(_ context.Context, token, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refresh[token] == userID {
		delete(m.refresh, token)
	}
	return nil
}

func (m *memTokens) DenyAccess(_ context.Context, jti string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.denied[jti] = true
	return nil
}

func (m *memTokens) IsDenied(_ context.Context, jti string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.denied[jti], nil
}

func (m *memTokens) FailedLogins(_ context.Context, email string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fails[email], nil
}

func (m *memTokens) RecordFailedLogin(_ context.Context, email string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fails[email]++
	return nil
}

func (m *memTokens) ResetFailedLogins(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fails, email)
	return nil
}

var testKeys struct {
	once            sync.Once
	private, public []byte
}

// keyPair generates one RSA key pair per test run (generation is slow).
func keyPair(t *testing.T) (privatePEM, publicPEM []byte) {
	t.Helper()
	testKeys.once.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		pub, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
		testKeys.private = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
		testKeys.public = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})
	})
	return testKeys.private, testKeys.public
}

type fixture struct {
	svc      Service
	users    *memUsers
	tokens   *memTokens
	verifier *authn.Verifier
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	priv, pub := keyPair(t)
	signer, err := authn.NewSigner(priv, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := authn.NewVerifier(pub)
	if err != nil {
		t.Fatal(err)
	}
	users, tokens := newMemUsers(), newMemTokens()
	svc, err := NewService(users, tokens, signer, 4) // bcrypt.MinCost keeps tests fast
	if err != nil {
		t.Fatal(err)
	}
	return fixture{svc: svc, users: users, tokens: tokens, verifier: verifier}
}
