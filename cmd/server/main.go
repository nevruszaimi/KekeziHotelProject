package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/ical"
	"KekeziHotelProject/internal/models"

	"gorm.io/gorm"
)

type NavPageData struct {
	LoggedIn  bool
	IsHost    bool
	UserEmail string
	UserRole  models.UserRole
}

type RoomsPageData struct {
	NavPageData
	Rooms []models.Room
}

type RoomDetailPageData struct {
	NavPageData
	Room models.Room
}

type HostPageData struct {
	NavPageData
	HostEmail string
	Rooms     []models.Room
	Bookings  []models.Booking
	Blocks    []models.AvailabilityBlock
}

type TicketPageData struct {
	NavPageData
	Token    string
	Booking  models.Booking
	Room     models.Room
	CheckIn  string
	CheckOut string
}

type MyStayItem struct {
	Booking  models.Booking
	Room     models.Room
	CheckIn  string
	CheckOut string
}

type MyStayPageData struct {
	NavPageData
	Items []MyStayItem
}

type RateRow struct {
	Guests      int
	NightlyRate float64
}

type HostRoomEditPageData struct {
	NavPageData
	Room          models.Room
	RateRows      []RateRow
	AmenitiesText string
	Saved         bool
}

func renderTemplate(w http.ResponseWriter, r *http.Request, templateName string, data any, status int) {
	tmplPath := filepath.Join("web", "templates", templateName)
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func loadICalFeedsFromEnv() []ical.RoomFeed {
	raw := strings.TrimSpace(os.Getenv("BOOKING_ICS_FEEDS"))
	if raw == "" {
		return nil
	}

	var feeds []ical.RoomFeed
	for entry := range strings.SplitSeq(raw, ",") {
		parts := strings.SplitN(strings.TrimSpace(entry), "=", 2)
		if len(parts) != 2 {
			continue
		}
		roomID64, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
		if err != nil || roomID64 == 0 {
			continue
		}
		url := strings.TrimSpace(parts[1])
		if url != "" {
			feeds = append(feeds, ical.RoomFeed{
				RoomID: uint(roomID64),
				ICSURL: url,
			})
		}
	}
	return feeds
}

func main() {
	db, err := database.Connect()
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	if err := database.SeedRooms(db); err != nil {
		log.Fatalf("seed rooms failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if feeds := loadICalFeedsFromEnv(); len(feeds) > 0 {
		syncer := ical.NewSyncer(db, feeds, 15*time.Minute)
		go syncer.Start(ctx, func(syncErr error) {
			log.Printf("ical sync warning: %v", syncErr)
		})
	}

	authMgr := auth.NewManager(db)
	authHandlers := auth.NewHandlers(authMgr)
	bookingSvc := booking.NewService(db)

	hostEmail := strings.ToLower(strings.TrimSpace(os.Getenv("HOST_EMAIL")))
	if hostEmail == "" {
		hostEmail = database.DefaultHostEmail
	}

	buildNavData := func(r *http.Request) NavPageData {
		sess, ok := authMgr.ReadSession(r)
		if !ok {
			return NavPageData{}
		}
		return NavPageData{
			LoggedIn:  true,
			IsHost:    sess.Role == models.RoleHost,
			UserEmail: sess.Email,
			UserRole:  sess.Role,
		}
	}

	mux := http.NewServeMux()

	staticDir := filepath.Join("web", "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		renderTemplate(w, r, "index.html", buildNavData(r), http.StatusOK)
	})

	mux.HandleFunc("GET /rooms", func(w http.ResponseWriter, r *http.Request) {
		rooms, err := bookingSvc.ListRooms()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for i := range rooms {
			booking.HydrateRoomPresentation(&rooms[i])
		}

		renderTemplate(w, r, "rooms.html", RoomsPageData{
			NavPageData: buildNavData(r),
			Rooms:       rooms,
		}, http.StatusOK)
	})

	mux.HandleFunc("GET /rooms/{slug}", func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSpace(r.PathValue("slug"))
		if slug == "" {
			http.NotFound(w, r)
			return
		}

		rooms, err := bookingSvc.ListRooms()
		if err == nil {
			for i := range rooms {
				if rooms[i].Slug == slug {
					booking.HydrateRoomPresentation(&rooms[i])
					renderTemplate(w, r, "room_detail.html", RoomDetailPageData{
						NavPageData: buildNavData(r),
						Room:        rooms[i],
					}, http.StatusOK)
					return
				}
			}
		}

		for _, rm := range catalog.DefaultRooms() {
			if rm.Slug == slug {
				booking.HydrateRoomPresentation(&rm)
				renderTemplate(w, r, "room_detail.html", RoomDetailPageData{
					NavPageData: buildNavData(r),
					Room:        rm,
				}, http.StatusOK)
				return
			}
		}

		http.NotFound(w, r)
	})

	mux.HandleFunc("GET /city", func(w http.ResponseWriter, r *http.Request) {
		renderTemplate(w, r, "city.html", buildNavData(r), http.StatusOK)
	})

	mux.HandleFunc("GET /login", authHandlers.HandleLoginPage)
	mux.HandleFunc("POST /login", authHandlers.HandleLoginSubmit)
	mux.HandleFunc("POST /register", authHandlers.HandleRegisterSubmit)
	mux.HandleFunc("POST /logout", authHandlers.HandleLogout)

	requireHost := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			sess, ok := authMgr.ReadSession(r)
			if !ok {
				http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
				return
			}
			if sess.Role != models.RoleHost {
				http.Redirect(w, r, "/rooms", http.StatusSeeOther)
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("GET /host", requireHost(func(w http.ResponseWriter, r *http.Request) {
		rooms, err := bookingSvc.ListRooms()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		bookings, err := bookingSvc.ListAllBookings()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		blocks, err := bookingSvc.ListAllBlocks()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		renderTemplate(w, r, "host.html", HostPageData{
			NavPageData: buildNavData(r),
			HostEmail:   hostEmail,
			Rooms:       rooms,
			Bookings:    bookings,
			Blocks:      blocks,
		}, http.StatusOK)
	}))

	mux.HandleFunc("POST /host/blocks", requireHost(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid block form", http.StatusBadRequest)
			return
		}
		roomID64, err := strconv.ParseUint(r.FormValue("room_id"), 10, 64)
		if err != nil || roomID64 == 0 {
			http.Error(w, "Invalid room selection", http.StatusBadRequest)
			return
		}
		if _, err := bookingSvc.AddManualBlock(uint(roomID64), r.FormValue("start_date"), r.FormValue("end_date")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "/host", http.StatusSeeOther)
	}))

	mux.HandleFunc("POST /host/blocks/{id}/delete", requireHost(func(w http.ResponseWriter, r *http.Request) {
		blockID64, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
		if err != nil || blockID64 == 0 {
			http.Error(w, "Invalid block ID", http.StatusBadRequest)
			return
		}
		if err := bookingSvc.DeleteBlock(uint(blockID64)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/host", http.StatusSeeOther)
	}))

	mux.HandleFunc("GET /ticket/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.PathValue("token"))
		b, rm, err := bookingSvc.GetBookingByTicketToken(token)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		renderTemplate(w, r, "ticket.html", TicketPageData{
			NavPageData: buildNavData(r),
			Token:       b.TicketToken,
			Booking:     *b,
			Room:        *rm,
			CheckIn:     b.CheckIn.Format("2006-01-02"),
			CheckOut:    b.CheckOut.Format("2006-01-02"),
		}, http.StatusOK)
	})

	mux.HandleFunc("GET /my-stay", func(w http.ResponseWriter, r *http.Request) {
		sess, ok := authMgr.ReadSession(r)
		if !ok {
			http.Redirect(w, r, "/login?next=/my-stay", http.StatusSeeOther)
			return
		}

		bookings, err := bookingSvc.ListBookingsByUserID(sess.UserID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		rooms, err := bookingSvc.ListRooms()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		roomByID := make(map[uint]models.Room, len(rooms))
		for _, rm := range rooms {
			roomByID[rm.ID] = rm
		}
		for _, fb := range catalog.DefaultRooms() {
			if _, exists := roomByID[fb.ID]; !exists {
				roomByID[fb.ID] = fb
			}
		}

		items := make([]MyStayItem, 0, len(bookings))
		for _, bk := range bookings {
			items = append(items, MyStayItem{
				Booking:  bk,
				Room:     roomByID[bk.RoomID],
				CheckIn:  bk.CheckIn.Format("2006-01-02"),
				CheckOut: bk.CheckOut.Format("2006-01-02"),
			})
		}

		renderTemplate(w, r, "my_stay.html", MyStayPageData{
			NavPageData: buildNavData(r),
			Items:       items,
		}, http.StatusOK)
	})

	parseBookingID := func(r *http.Request) (uint, bool) {
		id64, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
		if err != nil || id64 == 0 {
			return 0, false
		}
		return uint(id64), true
	}

	mux.HandleFunc("POST /host/bookings/{id}/accept", requireHost(func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseBookingID(r)
		if !ok {
			http.Error(w, "Invalid booking ID", http.StatusBadRequest)
			return
		}
		if err := bookingSvc.UpdateBookingStatus(id, "accepted"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/host", http.StatusSeeOther)
	}))

	mux.HandleFunc("POST /host/bookings/{id}/decline", requireHost(func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseBookingID(r)
		if !ok {
			http.Error(w, "Invalid booking ID", http.StatusBadRequest)
			return
		}
		if err := bookingSvc.UpdateBookingStatus(id, "declined"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/host", http.StatusSeeOther)
	}))

	mux.HandleFunc("POST /host/bookings/{id}/cancel", requireHost(func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseBookingID(r)
		if !ok {
			http.Error(w, "Invalid booking ID", http.StatusBadRequest)
			return
		}
		if err := bookingSvc.UpdateBookingStatus(id, "cancelled"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/host", http.StatusSeeOther)
	}))

	mux.HandleFunc("GET /host/rooms/{slug}/edit", requireHost(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSpace(r.PathValue("slug"))
		var room models.Room
		if err := db.
			Preload("OccupancyRates", func(tx *gorm.DB) *gorm.DB { return tx.Order("guests ASC") }).
			Preload("Amenities", func(tx *gorm.DB) *gorm.DB { return tx.Order("id ASC") }).
			Preload("Images", func(tx *gorm.DB) *gorm.DB { return tx.Order("sort_order ASC, id ASC") }).
			Where("slug = ?", slug).First(&room).Error; err != nil {
			http.NotFound(w, r)
			return
		}

		rateMap := make(map[int]float64, len(room.OccupancyRates))
		for _, occ := range room.OccupancyRates {
			rateMap[occ.Guests] = occ.NightlyRate
		}
		rateRows := make([]RateRow, 0, room.Capacity)
		for g := 1; g <= room.Capacity; g++ {
			val := rateMap[g]
			if val == 0 {
				val = room.NightlyRate
			}
			rateRows = append(rateRows, RateRow{Guests: g, NightlyRate: val})
		}

		lines := make([]string, 0, len(room.Amenities))
		for _, a := range room.Amenities {
			lines = append(lines, a.Label)
		}

		renderTemplate(w, r, "host_room_edit.html", HostRoomEditPageData{
			NavPageData:   buildNavData(r),
			Room:          room,
			RateRows:      rateRows,
			AmenitiesText: strings.Join(lines, "\n"),
			Saved:         r.URL.Query().Get("saved") == "1",
		}, http.StatusOK)
	}))

	mux.HandleFunc("POST /host/rooms/{slug}", requireHost(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSpace(r.PathValue("slug"))
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form", http.StatusBadRequest)
			return
		}

		var room models.Room
		if err := db.Where("slug = ?", slug).First(&room).Error; err != nil {
			http.NotFound(w, r)
			return
		}

		capacity, err := strconv.Atoi(r.FormValue("capacity"))
		if err != nil || capacity < 1 {
			capacity = room.Capacity
		}

		room.Name = strings.TrimSpace(r.FormValue("name"))
		room.Description = strings.TrimSpace(r.FormValue("description"))
		room.Capacity = capacity
		room.IsActive = r.FormValue("is_active") == "1"

		if err := db.Save(&room).Error; err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		_ = db.Where("room_id = ?", room.ID).Delete(&models.RoomOccupancyRate{}).Error
		var newRates []models.RoomOccupancyRate
		for g := 1; g <= capacity; g++ {
			raw := strings.TrimSpace(r.FormValue(fmt.Sprintf("rate_%d", g)))
			price, parseErr := strconv.ParseFloat(raw, 64)
			if parseErr != nil || price < 0 {
				price = room.NightlyRate
			}
			newRates = append(newRates, models.RoomOccupancyRate{
				RoomID:      room.ID,
				Guests:      g,
				NightlyRate: price,
			})
		}
		if len(newRates) > 0 {
			_ = db.Create(&newRates).Error
			_ = db.Model(&room).Update("nightly_rate", newRates[0].NightlyRate).Error
		}

		_ = db.Where("room_id = ?", room.ID).Delete(&models.RoomAmenity{}).Error
		var newAmenities []models.RoomAmenity
		for _, line := range strings.Split(r.FormValue("amenities"), "\n") {
			label := strings.TrimSpace(line)
			if label != "" {
				newAmenities = append(newAmenities, models.RoomAmenity{
					RoomID: room.ID,
					Label:  label,
				})
			}
		}
		if len(newAmenities) > 0 {
			_ = db.Create(&newAmenities).Error
		}

		http.Redirect(w, r, "/host/rooms/"+slug+"/edit?saved=1", http.StatusSeeOther)
	}))

	mux.HandleFunc("POST /host/rooms/{slug}/images", requireHost(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSpace(r.PathValue("slug"))
		var room models.Room
		if err := db.Where("slug = ?", slug).First(&room).Error; err != nil {
			http.NotFound(w, r)
			return
		}

		if err := r.ParseMultipartForm(20 << 20); err != nil {
			http.Error(w, "File too large", http.StatusBadRequest)
			return
		}

		uploadDir := filepath.Join("web", "static", "images", "rooms", "uploads", slug)
		if err := os.MkdirAll(uploadDir, 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		for _, fh := range r.MultipartForm.File["images"] {
			ext := strings.ToLower(filepath.Ext(fh.Filename))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
				continue
			}

			src, err := fh.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(src)
			src.Close()
			if err != nil || len(data) == 0 {
				continue
			}

			contentType := http.DetectContentType(data)
			img := models.RoomImage{
				RoomID:      room.ID,
				ContentType: contentType,
				Data:        data,
			}
			if err := db.Create(&img).Error; err == nil {
				_ = db.Model(&img).Update("url", fmt.Sprintf("/api/rooms/images/%d", img.ID)).Error
			}
		}

		http.Redirect(w, r, "/host/rooms/"+slug+"/edit", http.StatusSeeOther)
	}))

	mux.HandleFunc("GET /api/rooms/images/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
		if err != nil || id == 0 {
			http.NotFound(w, r)
			return
		}
		var img models.RoomImage
		if err := db.Select("data", "content_type").First(&img, uint(id)).Error; err != nil || len(img.Data) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", img.ContentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(img.Data)
	})

	mux.HandleFunc("POST /host/rooms/{slug}/images/{imageID}/delete", requireHost(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSpace(r.PathValue("slug"))
		imgID, err := strconv.ParseUint(r.PathValue("imageID"), 10, 64)
		if err != nil || imgID == 0 {
			http.Error(w, "Invalid image ID", http.StatusBadRequest)
			return
		}

		var img models.RoomImage
		if err := db.First(&img, uint(imgID)).Error; err == nil {
			if strings.HasPrefix(img.URL, "/static/images/rooms/uploads/") {
				diskPath := filepath.Join("web", strings.TrimPrefix(img.URL, "/"))
				_ = os.Remove(diskPath)
			}
			_ = db.Delete(&img).Error
		}

		http.Redirect(w, r, "/host/rooms/"+slug+"/edit", http.StatusSeeOther)
	}))

	mux.HandleFunc("GET /api/rooms/{slug}/availability", bookingSvc.HandleRoomAvailability)
	mux.HandleFunc("POST /api/reservations", bookingSvc.HandleCreateReservationWithAuth(authMgr))

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Printf("Hotel Kekezi running on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
