package auth

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

func TestRegistrationWithoutSMTP(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("SMTP_ADDR", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("SMTP_FROM", "sender@example.test")
	t.Setenv("SMTP_FROM_NAME", "")
	t.Setenv("SMTP_USER", "")
	t.Setenv("SMTP_PASSWORD", "")
	if err := MailConfigError(); err == nil || !strings.Contains(err.Error(), "SMTP_ADDR") {
		t.Fatal(err)
	}
	key := "signup:192.0.2.125"
	t.Cleanup(func() { limiter.Lock(); defer limiter.Unlock(); delete(limiter.clients, key) })
	mgr := &Manager{}
	handler := NewHandlers(mgr)
	for i := 0; i < 11; i++ {
		in := Signup{Name: "Test Guest", Phone: "+355 69 000 0000", Email: "guest@example.test", Password: "test-password", Confirmation: "test-password"}
		want := 503
		switch i {
		case 0:
			in.Phone = "invalid"
			want = 400
		case 1:
			in.Confirmation = "incorrect"
			want = 400
		case 10:
			want = 429
		}
		form := url.Values{"full_name": {in.Name}, "phone": {in.Phone}, "email": {in.Email}, "password": {in.Password}, "confirm_password": {in.Confirmation}}
		r := httptest.NewRequest("POST", "/register", strings.NewReader(form.Encode()))
		r.RemoteAddr = "192.0.2.125:8080"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if i%2 == 0 {
			w := httptest.NewRecorder()
			handler.HandleRegisterSubmit(w, r)
			if w.Code != want || (want == 503 && !strings.Contains(w.Body.String(), "Email verification unavailable. Please contact the hotel.")) {
				t.Fatalf("attempt %d: HTTP %d", i, w.Code)
			}
		} else {
			_, err := mgr.RegisterAndVerify(httptest.NewRecorder(), r, in, func(*gorm.DB, *models.User) (uint, error) { t.Fatal("unexpected hold"); return 0, nil })
			if problem, ok := err.(*SignupError); !ok || problem.Status != want {
				t.Fatalf("attempt %d: %v", i, err)
			}
		}
	}
}
