package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/models"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Config struct {
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	SubscriberEmail string
}

type Service struct {
	db      *gorm.DB
	cfg     Config
	client  webpush.HTTPClient
	running atomic.Bool
}

type SubscriptionPayload struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type NotificationPayload struct {
	EventID uint   `json:"eventId"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	URL     string `json:"url"`
}

func LoadConfigFromEnv() Config {
	sub := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if sub == "" {
		sub = strings.TrimSpace(os.Getenv("HOST_EMAIL"))
	}

	return Config{
		VAPIDPublicKey:  strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey: strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		SubscriberEmail: strings.TrimPrefix(sub, "mailto:"),
	}
}

func NewService(db *gorm.DB, cfg Config) *Service {
	return NewWithClient(db, cfg, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
}

func NewWithClient(db *gorm.DB, cfg Config, client webpush.HTTPClient) *Service {
	// Accept either padded or unpadded URL-safe VAPID pairs.
	cfg.VAPIDPublicKey = strings.TrimRight(strings.TrimSpace(cfg.VAPIDPublicKey), "=")
	cfg.VAPIDPrivateKey = strings.TrimRight(strings.TrimSpace(cfg.VAPIDPrivateKey), "=")
	return &Service{db: db, cfg: cfg, client: client}
}

func (s *Service) Enabled() bool { return s.configurationIssue() == "" }

func (s *Service) configurationIssue() string {
	if s.cfg.VAPIDPublicKey == "" || s.cfg.VAPIDPrivateKey == "" {
		return "missing VAPID key pair"
	}
	secret, err := base64.RawURLEncoding.DecodeString(s.cfg.VAPIDPrivateKey)
	if err != nil {
		return "invalid private key encoding"
	}
	private, err := ecdh.P256().NewPrivateKey(secret)
	if err != nil {
		return "invalid private key length or value"
	}
	if base64.RawURLEncoding.EncodeToString(private.PublicKey().Bytes()) != s.cfg.VAPIDPublicKey {
		return "VAPID key pair mismatch"
	}
	if s.cfg.SubscriberEmail == "" {
		return "missing VAPID_SUBJECT or HOST_EMAIL"
	}
	if addr, err := mail.ParseAddress(s.cfg.SubscriberEmail); err != nil || addr.Address != s.cfg.SubscriberEmail {
		u, e := url.Parse(s.cfg.SubscriberEmail)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return "invalid VAPID subject"
		}
	}
	return ""
}

func (s *Service) WorkerStatus() string {
	if issue := s.configurationIssue(); issue != "" {
		return "Push disabled: " + issue + "."
	}
	if !s.running.Load() {
		return "Push worker not running."
	}
	return "Push worker running."
}

func (s *Service) PublicKey() string {
	return s.cfg.VAPIDPublicKey
}

var errRegistrationStore = errors.New("device persistence failed")

func (s *Service) SaveSubscription(userID uint, raw SubscriptionPayload) (*models.PushSubscription, error) {
	endpoint := strings.TrimSpace(raw.Endpoint)
	p256dh := strings.TrimSpace(raw.Keys.P256dh)
	authKey := strings.TrimSpace(raw.Keys.Auth)

	u, err := url.Parse(endpoint)
	if err != nil || userID == 0 || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || len(endpoint) > 2048 {
		return nil, errors.New("invalid endpoint")
	}
	host := u.Hostname()
	if host != "fcm.googleapis.com" && host != "updates.push.services.mozilla.com" && host != "web.push.apple.com" && !strings.HasSuffix(host, ".notify.windows.com") && !strings.HasSuffix(host, ".push.apple.com") {
		return nil, errors.New("unsupported push service")
	}
	key, err := base64.RawURLEncoding.DecodeString(p256dh)
	if err != nil {
		return nil, err
	}
	if _, err := ecdh.P256().NewPublicKey(key); err != nil {
		return nil, err
	}
	auth, err := base64.RawURLEncoding.DecodeString(authKey)
	if err != nil || len(auth) != 16 {
		return nil, errors.New("invalid authentication key")
	}
	sub := models.PushSubscription{UserID: userID, Endpoint: endpoint, P256dh: p256dh, Auth: authKey}
	err = s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "endpoint"}}, DoUpdates: clause.AssignmentColumns([]string{"p256dh", "auth", "user_id"})}).Create(&sub).Error
	if err != nil {
		return nil, errRegistrationStore
	}
	return &sub, nil
}

func (s *Service) Manage(w http.ResponseWriter, r *http.Request, userID uint) {
	var payload SubscriptionPayload
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&payload) != nil || payload.Endpoint == "" {
		log.Print("push registration rejected: malformed subscription")
		http.Error(w, "Invalid subscription", 400)
		return
	}
	switch r.Method {
	case "DELETE":
		if err := s.db.Where("user_id=? AND endpoint=?", userID, payload.Endpoint).Delete(&models.PushSubscription{}).Error; err != nil {
			http.Error(w, "Cannot unsubscribe", 500)
			return
		}
	case "POST":
		if !s.Enabled() {
			log.Print("push registration rejected: disabled")
			http.Error(w, "Notifications unavailable", 503)
			return
		}
		sub, err := s.SaveSubscription(userID, payload)
		if err != nil {
			if errors.Is(err, errRegistrationStore) {
				log.Print("push registration failed: database write")
				http.Error(w, "Device registration unavailable", 503)
				return
			}
			log.Print("push registration failed: invalid endpoint or encryption keys")
			http.Error(w, "Cannot register this device", 400)
			return
		}
		log.Printf("push registration confirmed device=%d", sub.ID)
	default:
		http.Error(w, "Method not allowed", 405)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) Start(ctx context.Context) {
	if issue := s.configurationIssue(); issue != "" {
		log.Printf("push worker disabled: %s", issue)
		return
	}
	s.running.Store(true)
	defer s.running.Store(false)
	var devices, jobs, exhausted int64
	if s.db.Model(&models.PushSubscription{}).Count(&devices).Error == nil &&
		s.db.Model(&models.PushDelivery{}).Where("attempts<6").Count(&jobs).Error == nil &&
		s.db.Model(&models.PushDelivery{}).Where("attempts>=6").Count(&exhausted).Error == nil {
		log.Printf("push worker started devices=%d queued=%d exhausted=%d", devices, jobs, exhausted)
	} else {
		log.Print("push worker started; queue counts unavailable")
	}
	for ctx.Err() == nil {
		sent, err := s.Dispatch()
		if err != nil {
			log.Print("Push queue unavailable")
		}
		if !sent || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}
}

// TestDevice sends only to an already persisted device of this authenticated
// host. It probes provider acceptance independently of the reservation queue.
func (s *Service) TestDevice(w http.ResponseWriter, r *http.Request, userID uint) {
	if !s.Enabled() {
		http.Error(w, "Push disabled", 503)
		return
	}
	var input struct{ Endpoint string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || input.Endpoint == "" {
		http.Error(w, "Invalid device", 400)
		return
	}
	var sub models.PushSubscription
	err := s.db.Where("user_id=? AND endpoint=?", userID, input.Endpoint).First(&sub).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		http.Error(w, "Device not registered", 404)
		return
	}
	if err != nil {
		http.Error(w, "Device lookup failed", 503)
		return
	}
	code := s.send(sub, NotificationPayload{Body: "Test notification received. Open your dashboard.", URL: "/host"})
	if code == 404 || code == 410 {
		if err := s.db.Delete(&sub).Error; err != nil {
			http.Error(w, "Device cleanup failed", 500)
			return
		}
		http.Error(w, "Device expired", 410)
		return
	}
	if code < 200 || code >= 300 {
		http.Error(w, fmt.Sprintf("Push provider failed (%d)", code), 502)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) send(sub models.PushSubscription, notification NotificationPayload) int {
	data, _ := json.Marshal(notification)
	resp, err := webpush.SendNotification(data, &webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}}, &webpush.Options{Subscriber: s.cfg.SubscriberEmail, VAPIDPrivateKey: s.cfg.VAPIDPrivateKey, VAPIDPublicKey: s.cfg.VAPIDPublicKey, HTTPClient: s.client, TTL: 3600})
	if err != nil {
		log.Printf("push device=%d event=%d failed before provider response (signing, encryption or network)", sub.ID, notification.EventID)
		return 0
	}
	resp.Body.Close()
	log.Printf("push device=%d event=%d provider_http=%d", sub.ID, notification.EventID, resp.StatusCode)
	return resp.StatusCode
}

// SKIP LOCKED permits multiple workers. A crash rolls the claim back.
// Delivery is at least once. The notification tag groups updates per stay.
func (s *Service) Dispatch() (bool, error) {
	var processed bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var job models.PushDelivery
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("next_attempt<=now() AND attempts<6").Order("id").First(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		processed = true
		log.Printf("push claim job=%d event=%d device=%d attempt=%d", job.ID, job.EventID, job.SubscriptionID, job.Attempts+1)
		host := strings.TrimSpace(os.Getenv("HOST_EMAIL"))
		if host == "" {
			host = database.DefaultHostEmail
		}
		var sub models.PushSubscription
		err = tx.Joins("JOIN users ON users.id=push_subscriptions.user_id").Where("users.role=? AND lower(users.email)=?", models.RoleHost, strings.ToLower(host)).First(&sub, job.SubscriptionID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("push job=%d skipped: device missing or host changed", job.ID)
			return tx.Delete(&job).Error
		}
		if err != nil {
			return err
		}
		var event models.BookingEvent
		if err := tx.First(&event, job.EventID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return tx.Delete(&job).Error
			}
			return err
		}
		if job.Attempts > 0 {
			var newer int64
			if err := tx.Model(&models.BookingEvent{}).Where("booking_id=? AND id>?", event.BookingID, event.ID).Count(&newer).Error; err != nil {
				return err
			}
			if newer > 0 {
				log.Printf("push job=%d skipped: newer booking event", job.ID)
				return tx.Delete(&job).Error
			}
		}
		var stay models.Booking
		if err := tx.Select("id", "check_in", "check_out").First(&stay, event.BookingID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return tx.Delete(&job).Error
			}
			return err
		}
		body := "Reservation " + event.Status
		if event.Status == "pending" {
			body = "New reservation awaiting review"
		}
		body += fmt.Sprintf(" · #%d · %s – %s", stay.ID, stay.CheckIn.Format("02 Jan 2006"), stay.CheckOut.Format("02 Jan 2006"))
		code := s.send(sub, NotificationPayload{EventID: event.ID, Title: "Reservation update", Body: body, URL: fmt.Sprintf("/host#stay-%d", event.BookingID)})
		if code == 404 || code == 410 {
			if err := tx.Delete(&sub).Error; err != nil {
				return err
			}
			return tx.Delete(&job).Error
		}
		if code >= 200 && code < 300 {
			return tx.Delete(&job).Error
		}
		job.Attempts++
		job.NextAttempt = time.Now().Add(time.Minute * time.Duration(1<<uint(job.Attempts-1)))
		if job.Attempts < 6 {
			log.Printf("push job=%d retry scheduled attempt=%d", job.ID, job.Attempts+1)
		}
		if job.Attempts == 6 {
			log.Printf("Notification %d exhausted retries", job.ID)
			if err := tx.Exec("NOTIFY kekezi_inventory").Error; err != nil {
				return err
			}
		}
		return tx.Save(&job).Error
	})
	return processed, err
}
