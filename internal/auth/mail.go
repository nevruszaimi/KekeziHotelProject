package auth

import (
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Reject known temporary inboxes by domain boundary. Never infer the
// recipient from sender credentials, HOST_EMAIL, or a missing form field.
func disposableEmail(address string) bool {
	domain := strings.ToLower(address[strings.LastIndexByte(address, '@')+1:])
	for _, blocked := range []string{
		"10minutemail.com", "10minutemail.net", "mailinator.com", "guerrillamail.com",
		"guerrillamail.net", "guerrillamail.org", "sharklasers.com", "grr.la",
		"temp-mail.org", "temp-mail.io", "yopmail.com", "maildrop.cc", "dispostable.com",
		"getnada.com", "throwawaymail.com", "tempmail.com", "trashmail.com",
	} {
		if domain == blocked || strings.HasSuffix(domain, "."+blocked) {
			return true
		}
	}
	return false
}

func validMailbox(value string) bool {
	addr, err := mail.ParseAddress(value)
	return err == nil && addr.Address == value && !strings.ContainsAny(value, "\r\n")
}

func MailReady() bool { return MailConfigError() == nil }

func publicOrigin() string {
	return strings.TrimSpace(os.Getenv("PUBLIC_URL"))
}

func LogMailConfiguration() {
	for _, key := range []string{"PUBLIC_URL", "BREVO_API_KEY", "SMTP_ADDR", "SMTP_FROM", "SMTP_FROM_NAME", "SMTP_USER", "SMTP_PASSWORD"} {
		value, set := os.LookupEnv(key)
		state := "present"
		if !set {
			state = "missing"
		} else if value == "" {
			state = "empty"
		}
		log.Printf("verification pid=%d %s=%s", os.Getpid(), key, state)
	}
	if publicOrigin() != os.Getenv("PUBLIC_URL") {
		log.Print("verification: ignored surrounding whitespace in PUBLIC_URL")
	}
	if err := MailConfigError(); err != nil {
		log.Printf("verification configuration failed: %v", err)
		return
	}
	if brevoKey() != "" {
		log.Print("verification configuration valid (Brevo HTTPS API untested)")
		return
	}
	log.Print("verification configuration valid (SMTP connection untested)")
}

// MailConfigError names invalid settings without logging credentials.
func MailConfigError() error {
	raw := publicOrigin()
	if raw == "" {
		return errors.New("missing or empty PUBLIC_URL")
	}
	base, err := url.Parse(raw)
	if err != nil {
		return errors.New("PUBLIC_URL cannot be parsed as a URL")
	}
	if base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.Path != "" && base.Path != "/" {
		return errors.New("PUBLIC_URL requires a host and no credentials, path, query or fragment")
	}
	ip := net.ParseIP(base.Hostname())
	if base.Scheme != "https" && !(base.Scheme == "http" && (base.Hostname() == "localhost" || ip.IsLoopback())) {
		return errors.New("PUBLIC_URL requires HTTPS or loopback HTTP")
	}
	if !validMailbox(os.Getenv("SMTP_FROM")) {
		return errors.New("SMTP_FROM requires a bare sender address")
	}
	if strings.ContainsAny(os.Getenv("SMTP_FROM_NAME"), "\r\n") {
		return errors.New("optional SMTP_FROM_NAME contains a line break")
	}
	if key := brevoKey(); key != "" {
		if strings.ContainsAny(key, "\r\n") {
			return errors.New("invalid BREVO_API_KEY format")
		}
		return nil
	}
	user, pass := os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD")
	if (user == "") != (pass == "") {
		return errors.New("set SMTP_USER and SMTP_PASSWORD together")
	}
	host, port, err := net.SplitHostPort(os.Getenv("SMTP_ADDR"))
	n, parseErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host == "" || parseErr != nil || n == 0 {
		return errors.New("SMTP_ADDR requires host:port")
	}
	return nil
}

// SMTP replies can echo addresses or credentials. Only log fixed stages and numeric codes.
func deliveryFailure(stage string, err error) error {
	var reply *textproto.Error
	var network net.Error
	var dns *net.DNSError
	reason := "transport or protocol error"
	switch {
	case errors.As(err, &reply):
		reason = fmt.Sprintf("SMTP status %d", reply.Code)
	case errors.As(err, &network) && network.Timeout():
		reason = "timeout"
	case errors.As(err, &dns):
		reason = "DNS lookup failed"
	}
	safe := fmt.Errorf("SMTP delivery failed at %s (%s)", stage, reason)
	log.Print(safe)
	return safe
}

// Plain delivery is permitted only to a literal loopback test server.
func SendVerification(to, code string) error {
	if err := MailConfigError(); err != nil {
		log.Printf("verification configuration failed: %v", err)
		return err
	}
	if !validMailbox(to) || disposableEmail(to) || !ValidCode(code) {
		return errors.New("invalid verification recipient or code")
	}
	return sendMail(to, rand.Text(), "Verify your hotel account", "Your verification code: "+code+"\r\n\r\nEnter this code on the verification page. It expires in 15 minutes and works once. Do not share it. Resending does not extend a room hold.\r\n\r\nIf you did not request this, ignore this message.")
}

// SendReservationUpdate uses the verified account address, never editable booking details.
func SendReservationUpdate(to string, eventID, bookingID uint, status, arrival, departure string) error {
	if err := MailConfigError(); err != nil {
		return err
	}
	if !validMailbox(to) || disposableEmail(to) {
		return errors.New("invalid reservation recipient")
	}
	messages := map[string]string{
		"pending":   "We received your request. It is awaiting host approval.",
		"accepted":  "The host accepted your reservation.",
		"confirmed": "Your reservation is confirmed.",
		"declined":  "The host declined your request.",
		"cancelled": "Your reservation was cancelled.",
		"expired":   "Your reservation hold has expired.",
	}
	text, ok := messages[status]
	if !ok {
		return errors.New("unsupported reservation status")
	}
	body := fmt.Sprintf("%s\r\n\r\nStay: %s to %s\r\nSign in to review your reservations: %s/my-stay", text, arrival, departure, strings.TrimSuffix(publicOrigin(), "/"))
	return sendMail(to, fmt.Sprintf("reservation-%d-%d", bookingID, eventID), fmt.Sprintf("Reservation #%d - %s", bookingID, status), body)
}

func sendMail(to, messageID, subject, body string) error {
	if key := brevoKey(); key != "" {
		return sendBrevo(key, to, messageID, subject, body)
	}
	addr := os.Getenv("SMTP_ADDR")
	host, port, _ := net.SplitHostPort(addr)
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return deliveryFailure("connection", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	if port == "465" {
		secure := tls.Client(conn, cfg)
		if err = secure.Handshake(); err != nil {
			return deliveryFailure("TLS handshake", err)
		}
		conn = secure
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return deliveryFailure("SMTP greeting", err)
	}
	defer c.Close()
	if port != "465" && !net.ParseIP(host).IsLoopback() {
		if err = c.StartTLS(cfg); err != nil {
			return deliveryFailure("STARTTLS", err)
		}
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if err = c.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return deliveryFailure("authentication", err)
		}
	}
	from := os.Getenv("SMTP_FROM")
	if err = c.Mail(from); err != nil {
		return deliveryFailure("sender", err)
	}
	if err = c.Rcpt(to); err != nil {
		return deliveryFailure("recipient", err)
	}
	w, err := c.Data()
	if err != nil {
		return deliveryFailure("DATA", err)
	}

	sender := mail.Address{Name: strings.TrimSpace(os.Getenv("SMTP_FROM_NAME")), Address: from}
	domain := from[strings.LastIndexByte(from, '@')+1:]
	_, err = fmt.Fprintf(w, "Date: %s\r\nMessage-ID: <%s@%s>\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", time.Now().Format(time.RFC1123Z), messageID, domain, sender.String(), to, subject, body)
	if err != nil {
		return deliveryFailure("message write", err)
	}
	if err = w.Close(); err != nil {
		return deliveryFailure("message acceptance", err)
	}
	return nil
}
