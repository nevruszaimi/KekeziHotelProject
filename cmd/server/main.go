package main

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/ical"
	"KekeziHotelProject/internal/models"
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
	for _, entry := range strings.Split(raw, ",") {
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

func defaultCatalogRooms() []models.Room {
	return []models.Room{
		{
			ID:          1,
			Name:        "Standard Double Room",
			Slug:        "standard-double-room",
			Description: "A quiet, well-appointed double room featuring a plush double bed, private bathroom, air conditioning, and warm traditional finishes.",
			Capacity:    2,
			NightlyRate: 65.00,
			Amenities: []models.RoomAmenity{
				{Label: "Double Bed"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			ID:          2,
			Name:        "Superior Triple Room I",
			Slug:        "superior-triple-room-1",
			Description: "Generously proportioned upper-floor room configured for up to three guests with private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    3,
			NightlyRate: 85.00,
			Amenities: []models.RoomAmenity{
				{Label: "Up to 3 Beds"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			ID:          3,
			Name:        "Superior Triple Room II",
			Slug:        "superior-triple-room-2",
			Description: "Bright, quiet triple accommodation for up to three guests with flexible sleeping arrangements, private bath, and climate control.",
			Capacity:    3,
			NightlyRate: 85.00,
			Amenities: []models.RoomAmenity{
				{Label: "Flexible Bedding"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			ID:          4,
			Name:        "Triple Room with City View",
			Slug:        "triple-room-city-view",
			Description: "Elevated room for up to three guests with views across the historic stone rooftops and valley hills.",
			Capacity:    3,
			NightlyRate: 95.00,
			Amenities: []models.RoomAmenity{
				{Label: "City View"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			ID:          5,
			Name:        "Economy Twin Room",
			Slug:        "economy-twin-room",
			Description: "Practical twin room with two separate beds for two guests, private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    2,
			NightlyRate: 55.00,
			Amenities: []models.RoomAmenity{
				{Label: "Two Twin Beds"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			ID:          6,
			Name:        "Family Suite",
			Slug:        "family-suite",
			Description: "Spacious multi-bed suite accommodating up to five guests with generous living space, private bathroom, and climate control.",
			Capacity:    5,
			NightlyRate: 120.00,
			Amenities: []models.RoomAmenity{
				{Label: "Living Space"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
	}
}

func main() {
	db, err := database.Connect()
	if err != nil {
		log.Fatalf("database init failed: %v", err)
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
			for _, rm := range rooms {
				if rm.Slug == slug {
					renderTemplate(w, r, "room_detail.html", RoomDetailPageData{
						NavPageData: buildNavData(r),
						Room:        rm,
					}, http.StatusOK)
					return
				}
			}
		}

		for _, rm := range booking.DefaultCatalogRooms() {
			if rm.Slug == slug {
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

	mux.HandleFunc("GET /api/rooms/{slug}/availability", bookingSvc.HandleRoomAvailability)
	mux.HandleFunc("POST /api/reservations", bookingSvc.HandleCreateReservation)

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
