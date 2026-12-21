package booking

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/models"
)

type UnavailableRange struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Reason    string `json:"reason"`
}

type AvailabilityResponse struct {
	Slug           string             `json:"slug"`
	RoomName       string             `json:"room_name"`
	Capacity       int                `json:"capacity"`
	NightlyRate    float64            `json:"nightly_rate"`
	OccupancyRates map[string]float64 `json:"occupancy_rates"`
	Unavailable    []UnavailableRange `json:"unavailable"`
}

type CreateReservationRequest struct {
	ExpectedTotalCents *int64 `json:"expected_total_cents"`
	Slug               string `json:"slug"`
	CheckIn            string `json:"check_in"`
	CheckOut           string `json:"check_out"`
	Guests             int    `json:"guests"`
	GuestName          string `json:"guest_name"`
	GuestEmail         string `json:"guest_email"`
	GuestPhone         string `json:"guest_phone"`
	Password           string `json:"password"`
	ConfirmPassword    string `json:"confirm_password"`
	Notes              string `json:"notes"`
}

type CreateReservationResponse struct {
	NightlyCents *int64 `json:"nightly_cents"`
	TotalCents   *int64 `json:"total_cents"`
	ID           uint   `json:"id"`
	TicketToken  string `json:"ticket_token"`
	TicketURL    string `json:"ticket_url"`
	Status       string `json:"status"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Service) HandleRoomAvailability(w http.ResponseWriter, r *http.Request) {
	var result AvailabilityResponse
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = loadAvailability(tx, strings.TrimSpace(r.PathValue("slug")))
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		code, msg := HTTPError(err)
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	writeJSON(w, 200, result)
}

func loadAvailability(db *gorm.DB, slug string) (AvailabilityResponse, error) {
	if slug == "" {
		return AvailabilityResponse{}, ErrInvalid
	}
	var room models.Room
	if err := db.Preload("OccupancyRates").Where("slug = ? AND is_active", slug).First(&room).Error; err != nil {
		return AvailabilityResponse{}, err
	}
	occupancyRates := make(map[string]float64, len(room.OccupancyRates))
	for _, r := range room.OccupancyRates {
		occupancyRates[strconv.Itoa(r.Guests)] = r.NightlyRate
	}

	var blocks []models.AvailabilityBlock
	if err := db.Where("room_id = ?", room.ID).Order("start_date ASC").Find(&blocks).Error; err != nil {
		return AvailabilityResponse{}, err
	}

	var bookings []models.Booking
	if err := roomBookings(db, room.ID, holdingStatuses()).
		Order("check_in ASC").
		Find(&bookings).Error; err != nil {
		return AvailabilityResponse{}, err
	}

	ranges := make([]UnavailableRange, 0, len(blocks)+len(bookings))
	for _, b := range blocks {
		ranges = append(ranges, UnavailableRange{
			StartDate: b.StartDate.Format("2006-01-02"),
			EndDate:   b.EndDate.Format("2006-01-02"),
			Reason:    "blocked",
		})
	}
	for _, bk := range bookings {
		ranges = append(ranges, UnavailableRange{
			StartDate: bk.CheckIn.Format("2006-01-02"),
			EndDate:   bk.CheckOut.Format("2006-01-02"),
			Reason:    "reserved",
		})
	}

	return AvailabilityResponse{
		Slug:           room.Slug,
		RoomName:       room.Name,
		Capacity:       room.Capacity,
		NightlyRate:    room.NightlyRate,
		OccupancyRates: occupancyRates,
		Unavailable:    ranges,
	}, nil

}

func (s *Service) HandleCreateReservationWithAuth(authMgr *auth.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.Allow(r, "reserve", 60) {
			writeJSON(w, 429, map[string]string{"error": "Too many requests. Try again later."})
			return
		}
		var req CreateReservationRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		if err := decoder.Decode(&req); err != nil || decoder.Decode(new(any)) != io.EOF {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON request body"})
			return
		}

		email := strings.TrimSpace(req.GuestEmail)
		if email != "" {
			addr, err := mail.ParseAddress(email)
			if err != nil || addr.Address != email || len(email) > 180 {
				writeJSON(w, 400, map[string]string{"error": "invalid email address"})
				return
			}
		}
		if len(req.GuestPhone) > 40 || len(req.GuestName) > 120 || len(req.Notes) > 2000 || len(req.Password) > 72 {
			writeJSON(w, 400, map[string]string{"error": "contact details, notes or password too long"})
			return
		}
		slug := strings.TrimSpace(req.Slug)
		if slug == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "room slug is required"})
			return
		}

		var room models.Room
		err := s.db.Where("slug = ? AND is_active", slug).First(&room).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "room not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load room"})
			return
		}

		if req.Guests < 1 || req.Guests > room.Capacity {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "guest count must be between 1 and room capacity",
			})
			return
		}

		checkIn, err := time.Parse("2006-01-02", strings.TrimSpace(req.CheckIn))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid check_in date (use YYYY-MM-DD)"})
			return
		}
		checkOut, err := time.Parse("2006-01-02", strings.TrimSpace(req.CheckOut))
		if err != nil || !checkOut.After(checkIn) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "check_out must be after check_in"})
			return
		}
		if s.pastCheckIn(checkIn, time.Now()) {
			writeJSON(w, 400, map[string]string{"error": "check-in date cannot be in the past"})
			return
		}
		var register bool
		var targetUserID uint
		var resolvedGuestName string
		resolvedEmail := strings.ToLower(strings.TrimSpace(req.GuestEmail))
		resolvedPhone := strings.TrimSpace(req.GuestPhone)

		var sess *auth.SessionData
		var loggedIn bool
		if authMgr != nil {
			sess, loggedIn = authMgr.ReadSession(r)
		}

		if loggedIn && sess != nil && sess.UserID != 0 {
			var existingUser models.User
			if err := s.db.First(&existingUser, sess.UserID).Error; err != nil {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "session invalid, please log in again"})
				return
			}
			if existingUser.VerifiedAt == nil && existingUser.Role != models.RoleHost {
				authMgr.SetVerificationContext(w, existingUser.ID)
				writeJSON(w, 202, map[string]string{"verification_url": "/verify"})
				return
			}
			targetUserID = existingUser.ID
			resolvedGuestName = existingUser.FullName
			if resolvedEmail == "" {
				resolvedEmail = existingUser.Email
			}
			if resolvedPhone == "" {
				resolvedPhone = existingUser.Phone
			}
		} else {
			if authMgr == nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "auth service unavailable"})
				return
			}
			if resolvedEmail == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email is required"})
				return
			}

			if req.Password == "" {
				writeJSON(w, 422, map[string]any{"needs_account_setup": true, "error": "Create an account to verify your request, or sign in with your existing password."})
				return
			}
			if req.ConfirmPassword == "" && !auth.Allow(r, "login", 20) {
				writeJSON(w, 429, map[string]string{"error": "Try again later"})
				return
			}
			invalidLogin := func() {
				writeJSON(w, 401, map[string]any{"requires_password": true, "error": "Sign in with your email and password or create an account."})
			}
			var existing models.User
			err := s.db.Where("LOWER(email) = ?", resolvedEmail).First(&existing).Error
			if err == nil {
				// A returning customer can also sign in through the account setup prompt.
				if req.ConfirmPassword != "" && !auth.Allow(r, "login", 20) {
					writeJSON(w, 429, map[string]string{"error": "Try again later"})
					return
				}
				authedUser, authErr := authMgr.Authenticate(resolvedEmail, req.Password)
				if authErr != nil {
					invalidLogin()
					return
				}
				if authedUser.VerifiedAt == nil && authedUser.Role != models.RoleHost {
					authMgr.SetVerificationContext(w, authedUser.ID)
					writeJSON(w, 202, map[string]string{"verification_url": "/verify"})
					return
				}
				authMgr.SetSessionCookie(w, authedUser)
				targetUserID = authedUser.ID
				resolvedGuestName = authedUser.FullName
				if resolvedPhone == "" {
					resolvedPhone = authedUser.Phone
				}
			} else if errors.Is(err, gorm.ErrRecordNotFound) {
				if req.ConfirmPassword == "" {
					invalidLogin()
					return
				}
				register = true
				resolvedGuestName = strings.TrimSpace(req.GuestName)
			} else {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check account"})
				return
			}
		}

		if !register && strings.TrimSpace(resolvedGuestName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "guest name is required"})
			return
		}

		input := CreateTicketInput{
			ExpectedTotalCents: req.ExpectedTotalCents,
			UserID:             targetUserID,
			RoomID:             room.ID,
			CheckIn:            checkIn,
			CheckOut:           checkOut,
			Guests:             req.Guests,
			GuestName:          resolvedGuestName,
			GuestEmail:         resolvedEmail,
			GuestPhone:         resolvedPhone,
			Notes:              strings.TrimSpace(req.Notes),
		}
		var bookingRecord *models.Booking
		var ticketToken string
		if register {
			var dest string
			dest, err = authMgr.RegisterAndVerify(w, r, auth.Signup{Name: resolvedGuestName, Email: resolvedEmail, Phone: resolvedPhone, Password: req.Password, Confirmation: req.ConfirmPassword}, func(tx *gorm.DB, user *models.User) (uint, error) {
				input.UserID = user.ID
				input.GuestName, input.GuestPhone, input.GuestEmail = user.FullName, user.Phone, user.Email
				scoped := *s
				scoped.db = tx
				var createErr error
				bookingRecord, _, createErr = scoped.create(input, true)
				if createErr != nil {
					return 0, createErr
				}
				return bookingRecord.ID, nil
			})
			if errors.Is(err, auth.ErrRegistered) {
				invalid := map[string]any{"error": err.Error(), "requires_password": true}
				writeJSON(w, 401, invalid)
				return
			}
			if problem, ok := err.(*auth.SignupError); ok {
				writeJSON(w, problem.Status, map[string]any{"error": problem.Message, "needs_account_setup": problem.Status == 400})
				return
			}
			if err == nil {
				writeJSON(w, 202, map[string]any{"verification_url": dest, "status": "verifying", "nightly_cents": bookingRecord.NightlyCents, "total_cents": bookingRecord.TotalCents})
				return
			}
		} else {
			bookingRecord, ticketToken, err = s.CreateTicket(input)
		}
		if err != nil {
			if errors.Is(err, ErrPriceChanged) {
				writeJSON(w, 409, map[string]any{"error": err.Error(), "price_changed": true})
				return
			}
			code, msg := HTTPError(err)
			writeJSON(w, code, map[string]string{"error": msg})
			return
		}

		writeJSON(w, http.StatusCreated, CreateReservationResponse{
			NightlyCents: bookingRecord.NightlyCents, TotalCents: bookingRecord.TotalCents,
			ID:          bookingRecord.ID,
			TicketToken: ticketToken,
			TicketURL:   "/ticket/" + ticketToken,
			Status:      string(bookingRecord.Status),
		})
	}
}

func HTTPError(err error) (int, string) {
	switch {
	case errors.Is(err, ErrNoRate), errors.Is(err, ErrPriceChanged), errors.Is(err, ErrCapacity), errors.Is(err, ErrChannel), errors.Is(err, ErrConflict), errors.Is(err, ErrBlocked), errors.Is(err, ErrTransition), errors.Is(err, ErrUnavailable):
		return 409, err.Error()
	case errors.Is(err, ErrInvalid):
		return 400, err.Error()
	case errors.Is(err, gorm.ErrRecordNotFound):
		return 404, "record not found"
	default:
		return 500, "unable to complete request"
	}
}
