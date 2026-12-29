package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/ical"
	"KekeziHotelProject/internal/models"
	"KekeziHotelProject/internal/push"

	"gorm.io/gorm"
)

type NavPageData struct {
	Hotel     models.Hotel
	Preview   bool
	Guide     *catalog.Guide
	Guides    []catalog.Guide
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
	History    map[uint][]models.BookingEvent
	Recent     []models.BookingEvent
	PushKey    string
	PushStatus string
	Failed     int64
	MailFailed int64
	NavPageData
	Calendars []ical.Status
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
	CanCancel bool
	Booking   models.Booking
	Room      models.Room
	CheckIn   string
	CheckOut  string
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
		inventoryError(w, err)
		return
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		inventoryError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = body.WriteTo(w)
}

func inventoryError(w http.ResponseWriter, err error) {
	code, msg := booking.HTTPError(err)
	http.Error(w, msg, code)
}

func main() {
	auth.LogMailConfiguration()
	db, err := database.Connect()
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	feeds, err := ical.Configure(os.Getenv("KEKEZI_CALENDARS"), os.Getenv("BOOKING_ICS_FEEDS"))
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range feeds {
		var room models.Room
		if db.First(&room, f.RoomID).Error != nil {
			log.Fatal("unknown calendar room ID")
		}
	}
	syncer := ical.NewSyncer(db, feeds)
	if len(feeds) > 0 {
		go syncer.Start(context.Background())
	}

	authMgr := auth.NewManager(db)
	authHandlers := auth.NewHandlers(authMgr)
	bookingSvc := booking.NewService(db)

	hostEmail := strings.ToLower(strings.TrimSpace(os.Getenv("HOST_EMAIL")))
	if hostEmail == "" {
		hostEmail = database.DefaultHostEmail
	}

	buildNavData := func(r *http.Request) NavPageData {
		hotel := hotelInfo(db)
		sess, ok := authMgr.ReadSession(r)
		if !ok {
			return NavPageData{Hotel: hotel}
		}
		return NavPageData{
			Hotel: hotel, LoggedIn: true,
			IsHost:    sess.Role == models.RoleHost,
			UserEmail: sess.Email,
			UserRole:  sess.Role,
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, "web/static/sw.js")
	})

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
			inventoryError(w, err)
			return
		}
		if !buildNavData(r).IsHost {
			rooms = slices.DeleteFunc(rooms, func(r models.Room) bool { return !r.IsActive })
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
				if rooms[i].Slug == slug && (rooms[i].IsActive || buildNavData(r).IsHost) {
					booking.HydrateRoomPresentation(&rooms[i])
					renderTemplate(w, r, "room_detail.html", RoomDetailPageData{
						NavPageData: buildNavData(r),
						Room:        rooms[i],
					}, http.StatusOK)
					return
				}
			}
		}

		if err != nil {
			inventoryError(w, err)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("GET /contact", func(w http.ResponseWriter, r *http.Request) {
		renderTemplate(w, r, "contact.html", buildNavData(r), 200)
	})

	mux.HandleFunc("GET /city", func(w http.ResponseWriter, r *http.Request) {
		data := buildNavData(r)
		data.Guides = catalog.Guides()
		renderTemplate(w, r, "city.html", data, 200)
	})
	mux.HandleFunc("GET /city/{slug}", func(w http.ResponseWriter, r *http.Request) {
		data := buildNavData(r)
		data.Guides = catalog.Guides()
		data.Guide = catalog.GuideBySlug(r.PathValue("slug"))
		if data.Guide == nil {
			http.NotFound(w, r)
			return
		}
		renderTemplate(w, r, "city.html", data, 200)
	})

	mux.HandleFunc("GET /verify", authHandlers.VerificationPage)
	mux.HandleFunc("POST /verify", bookingSvc.Verify(authMgr))
	mux.HandleFunc("POST /verify/resend", authHandlers.Resend)
	go func() {
		for {
			if err := bookingSvc.Expire(); err != nil {
				log.Print("hold expiry failed")
			}
			time.Sleep(30 * time.Second)
		}
	}()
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

	mux.HandleFunc("POST /host/settings", requireHost(settings(db)))
	notifications := push.NewService(db, push.LoadConfigFromEnv())
	go notifications.Start(context.Background())
	var feed inventoryFeed
	go feed.listen(context.Background())
	mux.HandleFunc("GET /host/events", requireHost(feed.stream(authMgr, models.RoleHost)))
	mux.HandleFunc("GET /my-stay/events", feed.stream(authMgr, models.RoleCustomer))
	go bookingSvc.StartReservationMail(context.Background())
	for _, route := range []string{"POST /host/subscription", "DELETE /host/subscription"} {
		mux.HandleFunc(route, requireHost(func(w http.ResponseWriter, r *http.Request) {
			sess, ok := authMgr.ReadSession(r)
			if !ok || sess.Role != models.RoleHost {
				http.Error(w, "Forbidden", 403)
				return
			}
			notifications.Manage(w, r, sess.UserID)
		}))
	}
	mux.HandleFunc("POST /host/subscription/test", requireHost(func(w http.ResponseWriter, r *http.Request) {
		session, ok := authMgr.ReadSession(r)
		if !ok || session.Role != models.RoleHost {
			http.Error(w, "Forbidden", 403)
			return
		}
		if !auth.Allow(r, "push-test", 6) {
			http.Error(w, "Try again later", 429)
			return
		}
		notifications.TestDevice(w, r, session.UserID)
	}))
	mux.HandleFunc("GET /private/calendar/{token}", syncer.Export)
	mux.HandleFunc("POST /host/sync/{id}", requireHost(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
		if err != nil || id == 0 {
			http.Error(w, "Invalid room", 400)
			return
		}
		if err := syncer.Sync(r.Context(), uint(id), r.PostFormValue("review")); err != nil {
			log.Printf("Room %d calendar: %s", id, err)
		}
		http.Redirect(w, r, "/host#calendars", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /host", requireHost(func(w http.ResponseWriter, r *http.Request) {
		rooms, err := bookingSvc.ListRooms()
		if err != nil {
			inventoryError(w, err)
			return
		}
		bookings, err := bookingSvc.ListAllBookings()
		if err != nil {
			inventoryError(w, err)
			return
		}
		blocks, err := bookingSvc.ListAllBlocks()
		if err != nil {
			inventoryError(w, err)
			return
		}

		history, recent, err := bookingSvc.History()
		if err != nil {
			inventoryError(w, err)
			return
		}
		var failed int64
		if err := db.Model(&models.PushDelivery{}).Where("attempts>=6").Count(&failed).Error; err != nil {
			inventoryError(w, err)
			return
		}
		var mailFailed int64
		if err := db.Model(&models.ReservationMail{}).Where("attempts>=6").Count(&mailFailed).Error; err != nil {
			inventoryError(w, err)
			return
		}
		key := ""
		if notifications.Enabled() {
			key = notifications.PublicKey()
		}
		for i := range rooms {
			booking.HydrateRoomPresentation(&rooms[i])
		}
		renderTemplate(w, r, "host.html", HostPageData{History: history, Recent: recent, PushKey: key, PushStatus: notifications.WorkerStatus(), Failed: failed, MailFailed: mailFailed,
			NavPageData: buildNavData(r),
			HostEmail:   hostEmail, Calendars: syncer.Status(),
			Rooms:    rooms,
			Bookings: bookings,
			Blocks:   blocks,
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
			inventoryError(w, err)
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
			inventoryError(w, err)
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
			inventoryError(w, err)
			return
		}

		session, ok := authMgr.ReadSession(r)
		if ok && session.UserID != b.UserID && session.Role != models.RoleHost {
			http.NotFound(w, r)
			return
		}
		if !ok {
			http.Redirect(w, r, "/login?next="+r.URL.EscapedPath(), 303)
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
			inventoryError(w, err)
			return
		}

		rooms, err := bookingSvc.ListRooms()
		if err != nil {
			inventoryError(w, err)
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
				CanCancel: sess.Role == models.RoleCustomer && bookingSvc.CanCustomerCancel(bk),
				Booking:   bk,
				Room:      roomByID[bk.RoomID],
				CheckIn:   bk.CheckIn.Format("2006-01-02"),
				CheckOut:  bk.CheckOut.Format("2006-01-02"),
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

	mux.HandleFunc("POST /my-stay/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		sess, ok := authMgr.ReadSession(r)
		if !ok || sess.Role != models.RoleCustomer {
			http.Error(w, "Customer sign-in required", 403)
			return
		}
		id, ok := parseBookingID(r)
		if !ok {
			http.Error(w, "Invalid reservation", 400)
			return
		}
		if err := bookingSvc.CancelOwnBooking(id, sess.UserID); err != nil {
			inventoryError(w, err)
			return
		}
		http.Redirect(w, r, "/my-stay", 303)
	})
	mux.HandleFunc("POST /host/bookings/{id}/accept", requireHost(func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseBookingID(r)
		if !ok {
			http.Error(w, "Invalid booking ID", http.StatusBadRequest)
			return
		}
		if err := bookingSvc.UpdateBookingStatus(id, "accepted"); err != nil {
			inventoryError(w, err)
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
			inventoryError(w, err)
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
			inventoryError(w, err)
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
			Preload("Images", func(tx *gorm.DB) *gorm.DB { return tx.Omit("Data").Order("sort_order ASC, id ASC") }).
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

		booking.HydrateRoomPresentation(&room)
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
		if err != nil || capacity < 1 || capacity > 10 || strings.TrimSpace(r.FormValue("name")) == "" {
			http.Error(w, "Invalid capacity or room name", 400)
			return
		}

		room.RoomNumber = strings.TrimSpace(r.FormValue("room_number"))
		room.Beds = strings.TrimSpace(r.FormValue("beds"))
		room.Area = strings.TrimSpace(r.FormValue("area"))
		room.Name = strings.TrimSpace(r.FormValue("name"))
		room.Description = strings.TrimSpace(r.FormValue("description"))
		if len(room.RoomNumber) > 30 || len(room.Name) > 120 || len(room.Beds) > 120 || len(room.Area) > 40 || len(room.Description) > 5000 {
			http.Error(w, "Room information too long", 400)
			return
		}
		room.Capacity = capacity
		room.IsActive = r.FormValue("is_active") == "1"

		var newRates []models.RoomOccupancyRate
		for g := 1; g <= capacity; g++ {
			raw := strings.TrimSpace(r.FormValue(fmt.Sprintf("rate_%d", g)))
			price, parseErr := strconv.ParseFloat(raw, 64)
			if raw != "" && (parseErr != nil || math.IsNaN(price) || math.IsInf(price, 0) || price < 0 || price >= 1e8) {
				http.Error(w, "Invalid rate", 400)
				return
			}
			if raw == "" {
				price = room.NightlyRate
			}
			newRates = append(newRates, models.RoomOccupancyRate{
				RoomID:      room.ID,
				Guests:      g,
				NightlyRate: price,
			})
		}
		var newAmenities []models.RoomAmenity
		for _, line := range strings.Split(r.FormValue("amenities"), "\n") {
			label := strings.TrimSpace(line)
			if len(label) > 120 || len(newAmenities) > 100 {
				http.Error(w, "Too many amenities or label too long", 400)
				return
			}
			if label != "" {
				newAmenities = append(newAmenities, models.RoomAmenity{
					RoomID: room.ID,
					Label:  label,
				})
			}
		}
		room.NightlyRate = newRates[0].NightlyRate
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := bookingSvc.LockRoomForEdit(tx, room.ID, capacity); err != nil {
				return err
			}
			if err := tx.Model(&room).Select("room_number", "beds", "area", "name", "description", "capacity", "is_active", "nightly_rate").Updates(&room).Error; err != nil {
				return err
			}
			if err := tx.Where("room_id = ?", room.ID).Delete(&models.RoomOccupancyRate{}).Error; err != nil {
				return err
			}
			if err := tx.Create(&newRates).Error; err != nil {
				return err
			}
			if err := tx.Where("room_id = ?", room.ID).Delete(&models.RoomAmenity{}).Error; err != nil {
				return err
			}
			if len(newAmenities) > 0 {
				return tx.Create(&newAmenities).Error
			}
			return nil
		}); err != nil {
			inventoryError(w, err)
			return
		}
		http.Redirect(w, r, "/host/rooms/"+slug+"/edit?saved=1", http.StatusSeeOther)
	}))

	for _, path := range []string{"POST /host/rooms/{slug}/images", "POST /host/rooms/{slug}/images/{imageID}/delete", "POST /host/rooms/{slug}/gallery"} {
		mux.HandleFunc(path, requireHost(gallery(db)))
	}
	mux.HandleFunc("GET /api/room-images/{id}", func(w http.ResponseWriter, r *http.Request) {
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

	mux.HandleFunc("GET /api/rooms/{slug}/quote", bookingSvc.HandleQuote)
	mux.HandleFunc("GET /api/rooms/{slug}/availability", bookingSvc.HandleRoomAvailability)
	mux.HandleFunc("POST /api/reservations", bookingSvc.HandleCreateReservationWithAuth(authMgr))

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := os.Getenv("BIND_ADDRESS") + ":" + port
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("Hotel Kekezi pid=%d could not bind: %v", os.Getpid(), err)
	}
	log.Printf("Hotel Kekezi pid=%d listening on %s", os.Getpid(), listener.Addr())
	server := &http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second, Handler: http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && !strings.HasSuffix(r.URL.Path, "/images") {
			r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		if strings.HasPrefix(r.URL.Path, "/ticket/") || strings.HasPrefix(r.URL.Path, "/host") || r.URL.Path == "/my-stay" {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		mux.ServeHTTP(w, r)
	}))}
	if err := server.Serve(listener); err != nil {
		log.Fatal(err)
	}
}
