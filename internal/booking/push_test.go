//go:build integration

package booking_test

import (
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/models"
	"KekeziHotelProject/internal/push"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
	"net/http"
	"testing"
	"time"
)

type device struct {
	calls int
	t     *testing.T
}

func (d *device) Do(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Authorization") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" || r.ContentLength < 100 {
		d.t.Fatal("missing authenticated encrypted payload")
	}
	code := []int{201, 503, 410}[d.calls]
	d.calls++
	return &http.Response{StatusCode: code, Body: http.NoBody}, nil
}
func TestPushLifecycle(t *testing.T) {
	db := booking.CalendarDatabase(t)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	host := models.User{Role: models.RoleHost, Email: "desk@example.test", FullName: "Host", PasswordHash: "unused"}
	t.Setenv("HOST_EMAIL", host.Email)
	check(db.Create(&host).Error)
	priv, pub, e := webpush.GenerateVAPIDKeys()
	check(e)
	client := &device{t: t}
	service := push.NewWithClient(db, push.Config{VAPIDPrivateKey: priv, VAPIDPublicKey: pub, SubscriberEmail: host.Email}, client)
	if !service.Enabled() {
		t.Fatal("invalid config")
	}
	var sub push.SubscriptionPayload
	k, e := ecdh.P256().GenerateKey(rand.Reader)
	check(e)
	sub.Keys.P256dh = base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
	sub.Keys.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	sub.Endpoint = "https://example.test"
	if _, e := service.SaveSubscription(host.ID, sub); e == nil {
		t.Fatal("invalid endpoint accepted")
	}
	sub.Endpoint = "https://fcm.googleapis.com/fcm/send/local"
	for range 2 {
		_, e = service.SaveSubscription(host.ID, sub)
		check(e)
	}
	s := booking.NewService(db)
	in := booking.CalendarFixture(t, db)
	rollback := errors.New("test rollback")
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, _, err := booking.NewService(tx).CreateTicket(in); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	for _, model := range []any{&models.BookingEvent{}, &models.PushDelivery{}, &models.ReservationMail{}} {
		var count int64
		check(db.Model(model).Count(&count).Error)
		if count != 0 {
			t.Fatalf("rolled-back %T was queued", model)
		}
	}
	b, _, e := s.CreateTicket(in)
	check(e)
	dispatch := func(want bool) {
		t.Helper()
		ok, e := service.Dispatch()
		check(e)
		if ok != want {
			t.Fatal("unexpected dispatch", ok)
		}
	}
	dispatch(true)
	dispatch(false)
	check(s.UpdateBookingStatus(b.ID, "declined"))
	check(s.UpdateBookingStatus(b.ID, "declined"))
	dispatch(true)
	dispatch(false)
	var retry models.PushDelivery
	check(db.First(&retry).Error)
	if retry.Attempts != 1 {
		t.Fatal(retry)
	}
	check(db.Model(&retry).Update("next_attempt", time.Now().Add(-time.Minute)).Error)
	dispatch(true)
	dispatch(false)
	var n int64
	check(db.Model(&models.PushSubscription{}).Count(&n).Error)
	if n != 0 || client.calls != 3 {
		t.Fatal(n, client.calls)
	}
	check(db.Model(&models.ReservationMail{}).Count(&n).Error)
	if n != 2 {
		t.Fatal("unexpected email jobs", n)
	}
	for _, path := range []string{"one", "two"} {
		sub.Endpoint = "https://fcm.googleapis.com/fcm/send/" + path
		_, e = service.SaveSubscription(host.ID, sub)
		check(e)
	}
	_, _, e = s.CreateTicket(in)
	check(e)
	check(db.Model(&models.PushDelivery{}).Count(&n).Error)
	if n != 2 {
		t.Fatal("expected two device jobs", n)
	}
}
