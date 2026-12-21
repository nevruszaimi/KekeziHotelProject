package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"
)

type mockBrevo func(*http.Request) (*http.Response, error)

func (f mockBrevo) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func setupBrevo(t *testing.T, transport mockBrevo) {
	t.Helper()
	for k, v := range map[string]string{"BREVO_API_KEY": "mock-secret", "PUBLIC_URL": "https://hotel.example", "SMTP_FROM": "desk@example.test", "SMTP_FROM_NAME": "Hotel SS KEKEZI", "SMTP_ADDR": "", "SMTP_USER": "", "SMTP_PASSWORD": "unused-secret"} {
		t.Setenv(k, v)
	}
	original := brevoClient
	client := *original
	client.Transport = transport
	brevoClient = &client
	t.Cleanup(func() { brevoClient = original })
}

func TestBrevoDelivery(t *testing.T) {
	var sent []brevoMessage
	setupBrevo(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://api.brevo.com/v3/smtp/email" || r.Header.Get("api-key") != "mock-secret" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatal("unexpected Brevo request")
		}
		var msg brevoMessage
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Fatal("invalid JSON")
		}
		if msg.Sender.Email != "desk@example.test" || msg.Sender.Name != "Hotel SS KEKEZI" || len(msg.To) != 1 || msg.To[0].Email != "guest@example.test" || len(msg.Headers["idempotencyKey"]) != 36 {
			t.Fatal("invalid envelope or idempotency key")
		}
		sent = append(sent, msg)
		return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader(`{"messageId":"accepted"}`))}, nil
	})
	if !MailReady() {
		t.Fatal("Brevo incorrectly requires SMTP credentials")
	}
	for range 2 {
		if err := SendVerification("guest@example.test", "012345"); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 2 || sent[0].Subject != "Verify your hotel account" || !strings.Contains(sent[0].Text, "Your verification code: 012345") || sent[0].Headers["idempotencyKey"] == sent[1].Headers["idempotencyKey"] {
		t.Fatal("incorrect verification email or reused resend identity")
	}
	for i, status := range []string{"pending", "accepted", "confirmed", "declined", "cancelled", "expired"} {
		if err := SendReservationUpdate("guest@example.test", uint(i+1), 9, status, "2030-01-01", "2030-01-03"); err != nil {
			t.Fatal(err)
		}
		msg := sent[i+2]
		if msg.Subject != "Reservation #9 - "+status || !strings.Contains(msg.Text, "2030-01-01 to 2030-01-03") || !strings.Contains(msg.Text, "https://hotel.example/my-stay") {
			t.Fatal("reservation content changed")
		}
	}
	t.Setenv("SMTP_FROM", "")
	if MailReady() {
		t.Fatal("missing sender accepted")
	}
}

func TestBrevoFailures(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })
	const sensitive = "mock-secret unused-secret 012345 guest@example.test"
	for _, tc := range []struct {
		name   string
		status int
		reason string
	}{
		{"auth", 401, "HTTP 401"}, {"forbidden", 403, "HTTP 403"}, {"rate", 429, "HTTP 429"}, {"server", 503, "HTTP 503"}, {"bad request", 400, "HTTP 400"}, {"redirect", 307, "HTTP 307"}, {"timeout", 0, "timeout"}, {"network", 0, "connection failure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			setupBrevo(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.name == "timeout" {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				if tc.status == 0 {
					return nil, errors.New(sensitive)
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://other.example.test/"}}, Body: io.NopCloser(strings.NewReader(sensitive))}, nil
			})
			if tc.name == "timeout" {
				brevoClient.Timeout = 20 * time.Millisecond
			}
			LogMailConfiguration()
			err := SendVerification("guest@example.test", "012345")
			if err == nil || !strings.Contains(err.Error(), tc.reason) || calls != 1 {
				t.Fatal("expected one sanitized transport failure")
			}
			for _, s := range strings.Fields(sensitive) {
				if strings.Contains(logs.String()+err.Error(), s) {
					t.Fatal("sensitive data exposed")
				}
			}
		})
	}
}

func TestBrevoDuplicateReceipt(t *testing.T) {
	msg := "duplicate address"
	setupBrevo(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"code":"duplicate_parameter","message":"` + msg + `"}`))}, nil
	})
	send := func() error {
		return SendReservationUpdate("guest@example.test", 7, 3, "pending", "2030-01-01", "2030-01-03")
	}
	if send() == nil {
		t.Fatal("unrelated API validation failure treated as success")
	}
	msg = "Email for the idempotency key has already been processed"
	if send() != nil {
		t.Fatal("duplicate receipt was retried")
	}
}
