//go:build integration

package booking_test

import (
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/models"
	"KekeziHotelProject/internal/push"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type device struct {
	calls int
	t     *testing.T
	codes []int
	stop  context.CancelFunc
}

func (d *device) Do(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Authorization") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" || r.ContentLength < 100 {
		d.t.Fatal("missing authenticated encrypted payload")
	}
	if d.calls >= len(d.codes) {
		d.t.Fatal("unexpected extra provider request")
	}
	code := d.codes[d.calls]
	d.calls++
	if d.stop != nil {
		d.stop()
	}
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
	client := &device{t: t, codes: []int{201, 503, 410, 201, 201, 201, 404}}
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
	// A fresh worker must be able to resume the previous process’s retry.
	service = push.NewWithClient(db, push.Config{VAPIDPrivateKey: priv, VAPIDPublicKey: pub, SubscriberEmail: host.Email}, client)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client.stop = cancel
	service.Start(ctx)
	client.stop = nil
	if ctx.Err() != context.Canceled {
		t.Fatal("restarted push worker did not pick up retry")
	}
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
	dispatch(true)
	dispatch(true)
	dispatch(false)

	// Use the HTTP registration handler with browser-shaped JSON. The provider
	// client remains local, even for the explicit test notification.
	body, err := json.Marshal(sub)
	check(err)
	manage := func(method string, owner uint, probe bool, want int) {
		t.Helper()
		req := httptest.NewRequest(method, "/host/subscription", bytes.NewReader(body))
		w := httptest.NewRecorder()
		if probe {
			service.TestDevice(w, req, owner)
		} else {
			service.Manage(w, req, owner)
		}
		if w.Code != want {
			t.Fatalf("device request returned %d want %d", w.Code, want)
		}
	}
	manage("POST", host.ID, false, 204)
	check(db.Model(&models.PushSubscription{}).Where("user_id=?", host.ID).Count(&n).Error)
	if n != 2 {
		t.Fatal("renewal duplicated a device")
	}
	manage("POST", in.UserID, true, 404)
	manage("POST", host.ID, true, 204)
	manage("POST", host.ID, true, 410)
	manage("POST", host.ID, true, 404)
	check(db.Model(&models.PushSubscription{}).Count(&n).Error)
	if n != 1 {
		t.Fatal("expired device cleanup affected another device")
	}
	sub.Endpoint = "https://fcm.googleapis.com/fcm/send/one"
	body, err = json.Marshal(sub)
	check(err)
	manage("DELETE", host.ID, false, 204)
	check(db.Model(&models.PushSubscription{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("unsubscription failed")
	}
}

func TestPushWorkerConfiguration(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VAPID_PUBLIC_KEY", pub+"=")
	t.Setenv("VAPID_PRIVATE_KEY", priv+"=")
	t.Setenv("HOST_EMAIL", "")
	t.Setenv("VAPID_SUBJECT", "")
	service := push.NewService(nil, push.LoadConfigFromEnv())
	if service.Enabled() || !strings.Contains(service.WorkerStatus(), "SUBJECT") {
		t.Fatal("missing subject not diagnosed")
	}
	service.Start(context.Background()) // disabled worker must exit before DB access
	t.Setenv("VAPID_SUBJECT", "mailto:host@example.test")
	service = push.NewService(nil, push.LoadConfigFromEnv())
	if !service.Enabled() || service.PublicKey() != pub {
		t.Fatal("valid padded keys rejected")
	}
	_, other, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VAPID_PUBLIC_KEY", other)
	service = push.NewService(nil, push.LoadConfigFromEnv())
	if service.Enabled() || !strings.Contains(service.WorkerStatus(), "mismatch") || strings.Contains(service.WorkerStatus(), priv) {
		t.Fatal("mismatched pair not safely diagnosed")
	}
}
