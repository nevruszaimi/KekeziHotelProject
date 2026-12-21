package auth

import (
	"net/http/httptest"
	"testing"
)

func TestVerificationContextAndCode(t *testing.T) {
	m := NewManager(nil)
	w := httptest.NewRecorder()
	m.SetVerificationContext(w, 42)
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.Path != "/verify" || c.Name == SessionCookieName {
		t.Fatal("unsafe verification cookie")
	}
	read := func() uint {
		r := httptest.NewRequest("POST", "/verify", nil)
		r.AddCookie(c)
		return m.VerificationUser(r)
	}
	if read() != 42 {
		t.Fatal("missing pending account")
	}
	c.Value = "43" + c.Value[2:]
	if read() != 0 {
		t.Fatal("accepted altered account")
	}
	if !ValidCode("001234") || ValidCode("12345") || ValidCode("1234567") || ValidCode("12345a") {
		t.Fatal("invalid six-digit check")
	}
	if m.CodeDigest(42, "001234") == m.CodeDigest(43, "001234") {
		t.Fatal("digest not account-specific")
	}
}

func TestVerificationAccountRateLimit(t *testing.T) {
	t.Cleanup(func() { limiter.Lock(); defer limiter.Unlock(); delete(limiter.clients, "email-code:1742") })
	for i := 1; i <= 7; i++ {
		if AllowCodeAttempt(1742) != (i <= 6) {
			t.Fatalf("unexpected result for attempt %d", i)
		}
	}
}
