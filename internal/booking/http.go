package booking

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/catalog"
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
	Slug            string `json:"slug"`
	CheckIn         string `json:"check_in"`
	CheckOut        string `json:"check_out"`
	Guests          int    `json:"guests"`
	GuestName       string `json:"guest_name"`
	GuestEmail      string `json:"guest_email"`
	GuestPhone      string `json:"guest_phone"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
	Notes           string `json:"notes"`
}

type CreateReservationResponse struct {
	ID          uint   `json:"id"`
	TicketToken string `json:"ticket_token"`
	TicketURL   string `json:"ticket_url"`
	Status      string `json:"status"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Service) HandleRoomAvailability(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing room slug"})
		return
	}

	var room models.Room
	if err := s.db.Preload("OccupancyRates").Where("slug = ?", slug).First(&room).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "room not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load room"})
		return
	}

	occupancyRates := make(map[string]float64, len(room.OccupancyRates))
	for _, r := range room.OccupancyRates {
		occupancyRates[strconv.Itoa(r.Guests)] = r.NightlyRate
	}

	var blocks []models.AvailabilityBlock
	if err := s.db.Where("room_id = ?", room.ID).Order("start_date ASC").Find(&blocks).Error; err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load availability blocks"})
		return
	}

	var bookings []models.Booking
	if err := s.db.
		Where("room_id = ? AND status IN ?", room.ID, []string{"accepted", "confirmed"}).
		Order("check_in ASC").
		Find(&bookings).Error; err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load bookings"})
		return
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

	writeJSON(w, http.StatusOK, AvailabilityResponse{
		Slug:           room.Slug,
		RoomName:       room.Name,
		Capacity:       room.Capacity,
		NightlyRate:    room.NightlyRate,
		OccupancyRates: occupancyRates,
		Unavailable:    ranges,
	})

}

func (s *Service) HandleCreateReservationWithAuth(authMgr *auth.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateReservationRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON request body"})
			return
		}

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

			var existing models.User
			err := s.db.Where("LOWER(email) = ?", resolvedEmail).First(&existing).Error
			if err == nil {
				if req.Password == "" {
					writeJSON(w, http.StatusUnauthorized, map[string]any{
						"error":             "An account with this email already exists. Enter your password to prove your identity and complete the booking.",
						"requires_password": true,
						"account_exists":    true,
					})
					return
				}

				authedUser, authErr := authMgr.Authenticate(resolvedEmail, req.Password)
				if authErr != nil {
					writeJSON(w, http.StatusUnauthorized, map[string]any{
						"error":             "Incorrect password for this account.",
						"requires_password": true,
						"account_exists":    true,
					})
					return
				}

				authMgr.SetSessionCookie(w, authedUser)
				targetUserID = authedUser.ID
				resolvedGuestName = authedUser.FullName
			} else if errors.Is(err, gorm.ErrRecordNotFound) {
				if req.Password == "" || req.ConfirmPassword == "" {
					writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
						"error":               "No account found with this email. Enter a password twice to create your account.",
						"needs_account_setup": true,
						"account_exists":      false,
					})
					return
				}
				if len(req.Password) < 8 {
					writeJSON(w, http.StatusBadRequest, map[string]any{
						"error":               "Password must be at least 8 characters.",
						"needs_account_setup": true,
						"account_exists":      false,
					})
					return
				}
				if req.Password != req.ConfirmPassword {
					writeJSON(w, http.StatusBadRequest, map[string]any{
						"error":               "Passwords do not match. Please enter the same password twice.",
						"needs_account_setup": true,
						"account_exists":      false,
					})
					return
				}

				guestName := strings.TrimSpace(req.GuestName)
				if guestName == "" {
					if atIdx := strings.Index(resolvedEmail, "@"); atIdx > 0 {
						guestName = resolvedEmail[:atIdx]
					} else {
						guestName = "Guest"
					}
				}

				newUser, regErr := authMgr.RegisterCustomer(guestName, resolvedEmail, resolvedPhone, req.Password)
				if regErr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{
						"error":               regErr.Error(),
						"needs_account_setup": true,
						"account_exists":      false,
					})
					return
				}

				authMgr.SetSessionCookie(w, newUser)
				targetUserID = newUser.ID
				resolvedGuestName = newUser.FullName
			} else {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to check account"})
				return
			}
		}

		slug := strings.TrimSpace(req.Slug)
		if slug == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "room slug is required"})
			return
		}

		var room models.Room
		err := s.db.Where("slug = ?", slug).First(&room).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			for _, fallback := range catalog.DefaultRooms() {
				if fallback.Slug == slug {
					room = models.Room{
						Name:        fallback.Name,
						Slug:        fallback.Slug,
						RoomNumber:  fallback.RoomNumber,
						Description: fallback.Description,
						Capacity:    fallback.Capacity,
						NightlyRate: fallback.NightlyRate,
						IsActive:    fallback.IsActive,
					}
					if createErr := s.db.Where("slug = ?", slug).FirstOrCreate(&room).Error; createErr != nil {
						writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to initialize room"})
						return
					}
					err = nil
					break
				}
			}
		}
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

		if strings.TrimSpace(resolvedGuestName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "guest name is required"})
			return
		}

		bookingRecord, ticketToken, err := s.CreateTicket(CreateTicketInput{
			UserID:     targetUserID,
			RoomID:     room.ID,
			CheckIn:    checkIn,
			CheckOut:   checkOut,
			Guests:     req.Guests,
			GuestName:  resolvedGuestName,
			GuestEmail: resolvedEmail,
			GuestPhone: resolvedPhone,
			Notes:      strings.TrimSpace(req.Notes),
		})
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusCreated, CreateReservationResponse{
			ID:          bookingRecord.ID,
			TicketToken: ticketToken,
			TicketURL:   "/ticket/" + ticketToken,
			Status:      string(bookingRecord.Status),
		})
	}
}

func (s *Service) HandleCreateReservation(w http.ResponseWriter, r *http.Request) {
	s.HandleCreateReservationWithAuth(nil)(w, r)
}
