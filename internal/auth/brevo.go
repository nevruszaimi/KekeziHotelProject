package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const brevoEndpoint = "https://api.brevo.com/v3/smtp/email"

func brevoKey() string { return strings.TrimSpace(os.Getenv("BREVO_API_KEY")) }

var brevoClient = &http.Client{
	Timeout: 12 * time.Second,
	// Never forward an API key or an email body to a redirect target.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type brevoAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type brevoMessage struct {
	Sender  brevoAddress      `json:"sender"`
	To      []brevoAddress    `json:"to"`
	Subject string            `json:"subject"`
	Text    string            `json:"textContent"`
	Headers map[string]string `json:"headers"`
}

// A deterministic UUID keeps the same identity across retries of a reservation
// event. Verification sends already have distinct random message IDs.
func brevoID(messageID string) string {
	b := sha256.Sum256([]byte(publicOrigin() + "\x00" + messageID))
	b[6] = b[6]&0x0f | 0x80
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Send once. The existing reservation worker owns retries. An ambiguous
// response must never trigger a second send through SMTP.
func sendBrevo(key, to, messageID, subject, body string) error {
	payload, err := json.Marshal(brevoMessage{
		Sender:  brevoAddress{Email: os.Getenv("SMTP_FROM"), Name: strings.TrimSpace(os.Getenv("SMTP_FROM_NAME"))},
		To:      []brevoAddress{{Email: to}},
		Subject: subject, Text: body,
		Headers: map[string]string{"idempotencyKey": brevoID(messageID)},
	})
	if err != nil {
		return errors.New("cannot encode Brevo message")
	}
	req, err := http.NewRequest(http.MethodPost, brevoEndpoint, bytes.NewReader(payload))
	if err != nil {
		return errors.New("cannot construct Brevo request")
	}
	req.Header.Set("api-key", key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := brevoClient.Do(req)
	if err != nil {
		// Transport errors and provider responses can contain sensitive data.
		reason := "connection failure"
		if os.IsTimeout(err) {
			reason = "timeout"
		}
		return brevoFailure(reason)
	}
	defer resp.Body.Close()
	response := io.LimitReader(resp.Body, 8192)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, response)
		return nil
	}
	if resp.StatusCode == http.StatusBadRequest {
		var problem struct{ Code, Message string }
		if json.NewDecoder(response).Decode(&problem) == nil && problem.Code == "duplicate_parameter" && strings.Contains(strings.ToLower(problem.Message), "idempoten") {
			// The provider recognized a prior submission of this same message.
			return nil
		}
	}
	return brevoFailure(fmt.Sprintf("HTTP %d", resp.StatusCode))
}

func brevoFailure(reason string) error {
	err := fmt.Errorf("Brevo delivery failed (%s)", reason)
	log.Print(err)
	return err
}
