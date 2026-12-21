//go:build integration

package booking

import (
	"crypto/rand"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Always create a fresh local database. Never call database.Connect or use DATABASE_URL.
func isolatedDB(t *testing.T) *gorm.DB {
	t.Helper()
	password := rand.Text()
	out, err := exec.Command("docker", "run", "--pull=never", "-d", "--rm",
		"--tmpfs", "/var/lib/postgresql/data", "-p", "127.0.0.1::5432",
		"-e", "POSTGRES_PASSWORD="+password, "-e", "POSTGRES_DB=inventory_test", "postgres:16").Output()
	check(t, err)
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		if err := exec.Command("docker", "stop", "-t", "2", id).Run(); err != nil {
			t.Errorf("stop test container %s: %v", id, err)
		}
	})
	out, err = exec.Command("docker", "port", id, "5432/tcp").Output()
	check(t, err)
	host, port, err := net.SplitHostPort(strings.TrimSpace(string(out)))
	check(t, err)
	if host != "127.0.0.1" {
		t.Fatalf("unexpected Docker binding %q", host)
	}
	dsn := fmt.Sprintf("host=127.0.0.1 port=%s user=postgres password=%s dbname=inventory_test sslmode=disable connect_timeout=2 statement_timeout=10000 TimeZone=Europe/Tirane", port, password)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	t.Cleanup(func() { pool.Close() })
	deadline := time.Now().Add(30 * time.Second)
	for {
		err = pool.Ping()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	check(t, db.AutoMigrate(&models.User{}, &models.Room{}, &models.RoomOccupancyRate{}, &models.Booking{}, &models.AvailabilityBlock{}, &models.BookingEvent{}, &models.ReservationMail{}, &models.Verification{}, &models.PushSubscription{}, &models.PushDelivery{}, &models.Hotel{}))
	return db
}

func fixture(t *testing.T, db *gorm.DB) CreateTicketInput {
	t.Helper()
	user := models.User{Email: rand.Text() + "@example.test", FullName: "Test Guest"}
	room := models.Room{Slug: rand.Text(), Name: "Test room", Capacity: 2, NightlyRate: 75}
	check(t, db.Create(&user).Error)
	check(t, db.Create(&room).Error)
	check(t, db.Create(&[]models.RoomOccupancyRate{{RoomID: room.ID, Guests: 1, NightlyRate: 75}, {RoomID: room.ID, Guests: 2, NightlyRate: 75}}).Error)
	start := time.Date(time.Now().Year()+2, 7, 10, 0, 0, 0, 0, time.UTC)
	return CreateTicketInput{RoomID: room.ID, UserID: user.ID, GuestName: user.FullName, Guests: 2, CheckIn: start, CheckOut: start.AddDate(0, 0, 3)}
}
