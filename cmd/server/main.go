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
		renderTemplate(w, r, "rooms.html", buildNavData(r), http.StatusOK)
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

	addr := ":8080"
	log.Printf("Hotel Kekezi running on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
