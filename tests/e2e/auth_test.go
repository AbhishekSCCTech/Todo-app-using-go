//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// AC-001: register returns 201 {id,email,created_at} and never echoes the password.
func TestAC001_RegisterCreatesAccount(t *testing.T) {
	email := uniqueEmail("reg")
	r := register(t, email, "s3cretpass")
	expectStatus(t, r, http.StatusCreated, "register")
	m := r.json(t)
	if _, ok := m["id"].(float64); !ok {
		t.Errorf("id missing or not a number: %s", r.Body)
	}
	if m["email"] != email {
		t.Errorf("email = %v, want %s", m["email"], email)
	}
	if s, _ := m["created_at"].(string); s == "" {
		t.Errorf("created_at missing: %s", r.Body)
	} else if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
		t.Errorf("created_at %q not RFC 3339: %v", s, err)
	}
	for _, k := range []string{"password", "password_hash"} {
		if _, ok := m[k]; ok {
			t.Errorf("response leaks %q: %s", k, r.Body)
		}
	}
	if strings.Contains(string(r.Body), "s3cretpass") {
		t.Errorf("response contains plaintext password: %s", r.Body)
	}
}

// AC-001/AC-003: password length is 8–72 bytes.
func TestAC001_AC003_PasswordLengthBoundaries(t *testing.T) {
	cases := []struct {
		name     string
		password string
		status   int
	}{
		{"7 bytes", strings.Repeat("a", 7), 400},
		{"8 bytes", strings.Repeat("a", 8), 201},
		{"72 bytes", strings.Repeat("a", 72), 201},
		{"73 bytes", strings.Repeat("a", 73), 400},
		{"37 x é = 74 bytes", strings.Repeat("é", 37), 400},
		{"36 x é = 72 bytes", strings.Repeat("é", 36), 201},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := register(t, uniqueEmail("pwlen"), c.password)
			if r.Status != c.status {
				t.Fatalf("status = %d, want %d; body %s", r.Status, c.status, r.Body)
			}
			if c.status == 400 && r.errCode() != "validation_failed" {
				t.Fatalf("code = %q, want validation_failed", r.errCode())
			}
		})
	}
}

// AC-002: duplicate email (case-insensitive) → 409 email_taken; original account unaffected.
func TestAC002_DuplicateEmailCaseInsensitive(t *testing.T) {
	local := "dup-" + strings.TrimSuffix(uniqueEmail("x"), "@e2e.example.com")
	email := local + "@e2e.example.com"
	expectStatus(t, register(t, email, "alicepass1"), http.StatusCreated, "first register")
	for _, variant := range []string{email, strings.ToUpper(local) + "@E2E.Example.COM"} {
		r := register(t, variant, "otherpass1")
		expectError(t, r, http.StatusConflict, "email_taken", "duplicate "+variant)
	}
	expectStatus(t, login(t, email, "alicepass1"), http.StatusOK, "original password still works")
	expectError(t, login(t, email, "otherpass1"), http.StatusUnauthorized, "invalid_credentials", "duplicate's password must not work")
}

// AC-003: invalid input → 400 validation_failed, and no account is created.
func TestAC003_RegisterValidation(t *testing.T) {
	x1 := uniqueEmail("x1")
	cases := []struct{ name, body string }{
		{"empty email", `{"email":"","password":"s3cretpass"}`},
		{"missing email", `{"password":"s3cretpass"}`},
		{"no at sign", `{"email":"not-an-email","password":"s3cretpass"}`},
		{"no domain", `{"email":"a@","password":"s3cretpass"}`},
		{"no local part", `{"email":"@b.com","password":"s3cretpass"}`},
		{"missing password", `{"email":"` + x1 + `"}`},
		{"short password", `{"email":"` + uniqueEmail("x2") + `","password":"short"}`},
		{"malformed JSON", `{"email":"` + uniqueEmail("x3") + `","password":`},
		{"empty body", ``},
		{"JSON array", `[]`},
		{"wrong type", `{"email":123,"password":"s3cretpass"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := do(t, http.MethodPost, authURL+"/v1/auth/register", c.body, "")
			expectError(t, r, http.StatusBadRequest, "validation_failed", c.name)
		})
	}
	// "missing password" must not have created the account.
	expectStatus(t, register(t, x1, "s3cretpass"), http.StatusCreated, "x1 can still register (no account was created)")
}

// AC-004: login with correct credentials → 200 Bearer token; email matched case-insensitively.
func TestAC004_LoginSuccess(t *testing.T) {
	email := uniqueEmail("login")
	expectStatus(t, register(t, email, "alicepass1"), http.StatusCreated, "register")
	r := login(t, email, "alicepass1")
	expectStatus(t, r, http.StatusOK, "login")
	m := r.json(t)
	tok, _ := m["access_token"].(string)
	if tok == "" || strings.Count(tok, ".") != 2 {
		t.Fatalf("access_token not a JWT: %s", r.Body)
	}
	if m["token_type"] != "Bearer" {
		t.Errorf("token_type = %v, want Bearer", m["token_type"])
	}
	if exp, _ := m["expires_in"].(float64); exp <= 0 {
		t.Errorf("expires_in = %v, want > 0", m["expires_in"])
	}
	expectStatus(t, do(t, http.MethodGet, authURL+"/v1/auth/me", nil, tok), http.StatusOK, "token works on /me")

	expectStatus(t, login(t, strings.ToUpper(email), "alicepass1"), http.StatusOK, "upper-case email login")
}

// AC-004: wrong password and unknown email → identical 401 invalid_credentials.
func TestAC004_LoginInvalidCredentialsIdentical(t *testing.T) {
	email := uniqueEmail("login")
	expectStatus(t, register(t, email, "alicepass1"), http.StatusCreated, "register")
	wrong := login(t, email, "wrongpass1")
	unknown := login(t, uniqueEmail("nobody"), "alicepass1")
	expectError(t, wrong, http.StatusUnauthorized, "invalid_credentials", "wrong password")
	expectError(t, unknown, http.StatusUnauthorized, "invalid_credentials", "unknown email")
	if string(wrong.Body) != string(unknown.Body) {
		t.Errorf("bodies differ: wrong=%s unknown=%s", wrong.Body, unknown.Body)
	}
}

// AC-004/AC-003: malformed login JSON → 400 validation_failed (D-017 Q-04).
func TestAC004_LoginMalformedJSON(t *testing.T) {
	r := do(t, http.MethodPost, authURL+"/v1/auth/login", `{"email":"a@b.com","password":`, "")
	expectError(t, r, http.StatusBadRequest, "validation_failed", "malformed login JSON")
}

// AC-005: /me and /validate with a valid token.
func TestAC005_MeAndValidate(t *testing.T) {
	u := newUser(t, "me")
	r := do(t, http.MethodGet, authURL+"/v1/auth/me", nil, u.Token)
	expectStatus(t, r, http.StatusOK, "/me")
	m := r.json(t)
	if int64(m["id"].(float64)) != u.ID || m["email"] != u.Email {
		t.Errorf("/me = %s, want id %d email %s", r.Body, u.ID, u.Email)
	}
	if s, _ := m["created_at"].(string); s == "" {
		t.Errorf("/me created_at missing: %s", r.Body)
	}
	if _, ok := m["password_hash"]; ok {
		t.Errorf("/me leaks password_hash")
	}

	r = do(t, http.MethodGet, authURL+"/v1/auth/validate", nil, u.Token)
	expectStatus(t, r, http.StatusOK, "/validate")
	m = r.json(t)
	if int64(m["user_id"].(float64)) != u.ID || m["email"] != u.Email {
		t.Errorf("/validate = %s, want user_id %d email %s", r.Body, u.ID, u.Email)
	}
}

// AC-006: bad tokens on the auth service → 401 unauthorized.
func TestAC006_AuthRejectsBadTokens(t *testing.T) {
	u := newUser(t, "badtok")
	other := newUser(t, "badtok2")
	cases := map[string]string{
		"missing":                "",
		"basic scheme":           "Basic dXNlcjpwYXNz",
		"bearer empty":           "Bearer ",
		"malformed":              "not.a.jwt",
		"garbage":                "abc",
		"different secret":       forgeJWT("HS256", claimsFor(u, "todo-platform-auth", time.Now().Add(time.Hour)), []byte("wrong-secret")),
		"alg none":               forgeJWT("none", claimsFor(u, "todo-platform-auth", time.Now().Add(time.Hour)), nil),
		"tampered payload (sub)": tamper(u.Token, other.ID),
	}
	if jwtSecret != "" {
		cases["expired (real key)"] = forgeJWT("HS256", claimsFor(u, "todo-platform-auth", time.Now().Add(-time.Minute)), []byte(jwtSecret))
		cases["wrong issuer (real key)"] = forgeJWT("HS256", claimsFor(u, "someone-else", time.Now().Add(time.Hour)), []byte(jwtSecret))
	}
	for name, tok := range cases {
		for _, path := range []string{"/v1/auth/me", "/v1/auth/validate"} {
			t.Run(name+" "+path, func(t *testing.T) {
				r := do(t, http.MethodGet, authURL+path, nil, tok)
				expectError(t, r, http.StatusUnauthorized, "unauthorized", name)
			})
		}
	}
	if jwtSecret != "" {
		// Positive control: a token forged with the real key and correct claims works,
		// proving the expired/wrong-iss rejections are due to those claims.
		good := forgeJWT("HS256", claimsFor(u, "todo-platform-auth", time.Now().Add(time.Hour)), []byte(jwtSecret))
		expectStatus(t, do(t, http.MethodGet, authURL+"/v1/auth/validate", nil, good), http.StatusOK, "control token")
	} else {
		t.Log("E2E_JWT_SECRET/JWT_SECRET not set: expired and wrong-issuer cases skipped")
	}
}
