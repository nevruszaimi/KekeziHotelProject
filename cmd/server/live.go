package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/models"
	"github.com/jackc/pgx/v5"
)

// One dedicated PostgreSQL session per server. A slow browser needs only the
// newest invalidation because each update reads an authoritative snapshot.
type inventoryFeed struct {
	mu      sync.Mutex
	clients map[chan struct{}]string
}

func (f *inventoryFeed) signal(owner string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for ch, customer := range f.clients {
		if customer != "" && owner != "*" && customer != owner {
			continue
		}
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (f *inventoryFeed) listen(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := pgx.Connect(ctx, database.DSN())
		if err == nil {
			_, err = conn.Exec(ctx, "LISTEN kekezi_inventory")
			if err == nil {
				f.signal("*") // recover commits missed while disconnected
				for {
					wait, cancel := context.WithTimeout(ctx, 30*time.Second)
					notification, err := conn.WaitForNotification(wait)
					cancel()
					if err != nil {
						if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
							break
						}
						probe, stop := context.WithTimeout(ctx, 5*time.Second)
						err = conn.Ping(probe)
						stop()
						if err != nil {
							break
						}
						continue
					}
					f.signal(notification.Payload)
				}
			}
			conn.Close(ctx)
		}
		log.Print("Inventory listener disconnected, retrying")
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (f *inventoryFeed) stream(m *auth.Manager, role models.UserRole) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		initial, ok := m.ReadSession(r)
		if !ok || initial.Role != role {
			http.Error(w, "Sign in required", http.StatusForbidden)
			return
		}
		owner := ""
		if role == models.RoleCustomer {
			owner = strconv.FormatUint(uint64(initial.UserID), 10)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Accel-Buffering", "no")
		rc := http.NewResponseController(w)
		ch := make(chan struct{}, 1)
		f.mu.Lock()
		if f.clients == nil {
			f.clients = make(map[chan struct{}]string)
		}
		f.clients[ch] = owner
		ch <- struct{}{}
		f.mu.Unlock()
		defer func() { f.mu.Lock(); delete(f.clients, ch); f.mu.Unlock() }()
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			var frame string
			select {
			case <-r.Context().Done():
				return
			case <-ch:
				frame = "retry: 2500\nevent: inventory\ndata: changed\n\n"
			case <-tick.C:
				frame = ": keepalive\n\n"
			}
			if sess, ok := m.ReadSession(r); !ok || sess.Role != role || sess.UserID != initial.UserID {
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprint(w, frame); err != nil || rc.Flush() != nil {
				return
			}
			_ = rc.SetWriteDeadline(time.Time{})
		}
	}
}
