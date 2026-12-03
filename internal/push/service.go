package push

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"KekeziHotelProject/internal/models"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
)

type Config struct {
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	SubscriberEmail string
}

type Service struct {
	db  *gorm.DB
	cfg Config
}

type SubscriptionPayload struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type NotificationPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

func LoadConfigFromEnv() Config {
	sub := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if sub == "" {
		hostEmail := strings.TrimSpace(os.Getenv("HOST_EMAIL"))
		if hostEmail == "" {
			hostEmail = "nevruszaimi11@gmail.com"
		}
		sub = "mailto:" + hostEmail
	}

	return Config{
		VAPIDPublicKey:  strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey: strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		SubscriberEmail: sub,
	}
}

func NewService(db *gorm.DB, cfg Config) *Service {
	return &Service{
		db:  db,
		cfg: cfg,
	}
}

func (s *Service) Enabled() bool {
	return s.cfg.VAPIDPublicKey != "" && s.cfg.VAPIDPrivateKey != ""
}

func (s *Service) PublicKey() string {
	return s.cfg.VAPIDPublicKey
}

func (s *Service) SaveSubscription(userID uint, raw SubscriptionPayload) (*models.PushSubscription, error) {
	endpoint := strings.TrimSpace(raw.Endpoint)
	p256dh := strings.TrimSpace(raw.Keys.P256dh)
	authKey := strings.TrimSpace(raw.Keys.Auth)

	if endpoint == "" || p256dh == "" || authKey == "" {
		return nil, errors.New("incomplete push subscription keys")
	}

	var existing models.PushSubscription
	err := s.db.Where("user_id = ? AND endpoint = ?", userID, endpoint).First(&existing).Error
	if err == nil {
		existing.P256dh = p256dh
		existing.Auth = authKey
		if saveErr := s.db.Save(&existing).Error; saveErr != nil {
			return nil, saveErr
		}
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	sub := models.PushSubscription{
		UserID:   userID,
		Endpoint: endpoint,
		P256dh:   p256dh,
		Auth:     authKey,
	}
	if createErr := s.db.Create(&sub).Error; createErr != nil {
		return nil, createErr
	}
	return &sub, nil
}

func (s *Service) NotifyUser(userID uint, notif NotificationPayload) {
	if !s.Enabled() || userID == 0 {
		return
	}

	var subs []models.PushSubscription
	if err := s.db.Where("user_id = ?", userID).Find(&subs).Error; err != nil {
		log.Printf("push: lookup subscriptions for user %d failed: %v", userID, err)
		return
	}

	bodyBytes, err := json.Marshal(notif)
	if err != nil {
		log.Printf("push: marshal payload failed: %v", err)
		return
	}

	for _, sub := range subs {
		wpSub := &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.P256dh,
				Auth:   sub.Auth,
			},
		}

		resp, sendErr := webpush.SendNotification(bodyBytes, wpSub, &webpush.Options{
			Subscriber:      s.cfg.SubscriberEmail,
			VAPIDPublicKey:  s.cfg.VAPIDPublicKey,
			VAPIDPrivateKey: s.cfg.VAPIDPrivateKey,
			TTL:             3600,
		})
		if sendErr != nil {
			log.Printf("push: send failed for sub %d: %v", sub.ID, sendErr)
			continue
		}
		_ = resp.Body.Close()

		// Clean up expired or revoked browser endpoints automatically.
		if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
			if delErr := s.db.Delete(&models.PushSubscription{}, sub.ID).Error; delErr != nil {
				log.Printf("push: cleanup stale sub %d failed: %v", sub.ID, delErr)
			}
		}
	}
}

func (s *Service) NotifyHost(hostEmail, notifTitle, notifBody, targetURL string) {
	if !s.Enabled() {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(hostEmail))
	if normalized == "" {
		return
	}

	var host models.User
	if err := s.db.Where("LOWER(email) = ?", normalized).First(&host).Error; err != nil {
		log.Printf("push: host user lookup failed (%s): %v", normalized, err)
		return
	}

	go s.NotifyUser(host.ID, NotificationPayload{
		Title: notifTitle,
		Body:  fmt.Sprintf("%s", notifBody),
		URL:   targetURL,
	})
}
