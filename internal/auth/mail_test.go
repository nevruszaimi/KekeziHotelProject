package auth

import (
	"bytes"
	"log"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestVerificationMailConfiguration(t *testing.T) {
	t.Setenv("BREVO_API_KEY", "")
	for k, v := range map[string]string{"SMTP_FROM": "sender@example.org", "SMTP_FROM_NAME": "Hotel SS KEKEZI", "SMTP_ADDR": "smtp.example.org:587", "SMTP_USER": "identity", "SMTP_PASSWORD": "local-test", "PUBLIC_URL": "http://127.0.0.1:8080"} {
		t.Setenv(k, v)
	}
	if !MailReady() {
		t.Fatal("valid sender config rejected")
	}
	for key, value := range map[string]string{"SMTP_FROM": "", "SMTP_FROM_NAME": "Host\r\nCc: test@example.org", "SMTP_ADDR": "mail.example.org:0", "SMTP_USER": "", "SMTP_PASSWORD": "", "PUBLIC_URL": "http://example.org"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if MailReady() {
				t.Fatal("invalid settings accepted")
			}
		})
	}
	for _, email := range []string{"", "a@example.com\r\nBcc: test@example.org", "a@Mailinator.com", "a@child.YOPMAIL.com"} {
		if validMailbox(email) && !disposableEmail(email) {
			t.Errorf("accepted %s", email)
		}
	}
	for _, domain := range []string{"yahoo.com", "outlook.com", "hotmail.com", "proton.me", "protonmail.com", "pm.me", "protonmail.ch", "vivaldi.net", "vivaldi.com", "notmailinator.com"} {
		email := "guest+test@" + domain
		if disposableEmail(email) || !validMailbox(email) {
			t.Errorf("rejected %s", domain)
		}
	}
}

func TestVerificationDiagnostics(t *testing.T) {
	t.Setenv("BREVO_API_KEY", "")
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(old) })
	for key, value := range map[string]string{
		"PUBLIC_URL": "http://localhost:8080  ", "SMTP_FROM": "private@example.test", "SMTP_FROM_NAME": "", "SMTP_ADDR": "private.example.test:587", "SMTP_USER": "private-login", "SMTP_PASSWORD": "private-secret",
	} {
		t.Setenv(key, value)
	}
	if !MailReady() || publicOrigin() != "http://localhost:8080" {
		t.Fatal("surrounding whitespace or absent display name rejected")
	}
	LogMailConfiguration()
	err := deliveryFailure("authentication", &textproto.Error{Code: 535, Msg: "private-provider-reply"})
	if strings.Contains(out.String()+err.Error(), "private") || strings.Contains(out.String(), "localhost") {
		t.Fatal("diagnostics exposed a value")
	}
	for _, want := range []string{"SMTP_PASSWORD=present", "SMTP_USER=present", "SMTP_FROM_NAME=empty", "SMTP_FROM=present", "SMTP_ADDR=present", "PUBLIC_URL=present", "authentication (SMTP status 535)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing diagnostic %s", want)
		}
	}
	t.Setenv("PUBLIC_URL", "http://localhost:8080 /")
	if MailReady() {
		t.Fatal("accepted internal whitespace")
	}
}

func TestResendLimit(t *testing.T) {
	r := httptest.NewRequest("POST", "/verify/resend", nil)
	r.RemoteAddr = "192.0.2.111:8888"
	key := "resend:192.0.2.111"
	t.Cleanup(func() { limiter.Lock(); defer limiter.Unlock(); delete(limiter.clients, key) })
	for i := 1; i <= 7; i++ {
		if Allow(r, "resend", 6) != (i <= 6) {
			t.Fatalf("attempt %d", i)
		}
	}
}
