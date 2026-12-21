package database

import (
	"fmt"
	"os"
	"strings"

	"KekeziHotelProject/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const DefaultHostEmail = "nevruszaimi11@gmail.com"

func DSN() string {
	dsn := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(dsn) == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=kekezi_hotel port=5432 sslmode=disable TimeZone=Europe/Tirane"
	}

	return dsn
}

func Connect() (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(DSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	if err := db.AutoMigrate(
		&models.User{},
		&models.Room{},
		&models.RoomOccupancyRate{},
		&models.RoomAmenity{},
		&models.RoomImage{},
		&models.Booking{},
		&models.AvailabilityBlock{},
		&models.ArrivalState{},
		&models.Hotel{}, &models.Verification{}, &models.BookingEvent{}, &models.ReservationMail{}, &models.PushSubscription{}, &models.PushDelivery{},
	); err != nil {
		return nil, fmt.Errorf("migrate tables: %w", err)
	}

	if err := seedDefaultData(db); err != nil {
		return nil, fmt.Errorf("seed data: %w", err)
	}

	return db, nil
}

func seedDefaultData(db *gorm.DB) error {
	hostEmail := strings.ToLower(strings.TrimSpace(os.Getenv("HOST_EMAIL")))
	if hostEmail == "" {
		hostEmail = DefaultHostEmail
	}

	envPassword := strings.TrimSpace(os.Getenv("HOST_PASSWORD"))

	var host models.User
	err := db.Where("LOWER(email) = ?", hostEmail).First(&host).Error
	if err == gorm.ErrRecordNotFound {
		password := envPassword
		if password == "" {
			return fmt.Errorf("set HOST_PASSWORD to provision the initial host")
		}

		hash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if hashErr != nil {
			return hashErr
		}

		host = models.User{
			FullName:     "Hotel Host",
			Email:        hostEmail,
			PasswordHash: string(hash),
			Role:         models.RoleHost,
		}
		if err := db.Create(&host).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		if host.Role != models.RoleHost {
			return fmt.Errorf("HOST_EMAIL belongs to a customer; configure a separate host account")
		}
	}

	if err := SeedRooms(db); err != nil {
		return fmt.Errorf("seed rooms: %w", err)
	}

	return nil
}
