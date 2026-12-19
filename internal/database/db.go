package database

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"KekeziHotelProject/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const DefaultHostEmail = "nevruszaimi11@gmail.com"

func Connect() (*gorm.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(dsn) == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=kekezi_hotel port=5432 sslmode=disable TimeZone=Europe/Tirane"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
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
			password = randomSecret()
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
		updates := map[string]any{}
		if host.Role != models.RoleHost {
			updates["role"] = models.RoleHost
		}
		if envPassword != "" {
			hash, hashErr := bcrypt.GenerateFromPassword([]byte(envPassword), bcrypt.DefaultCost)
			if hashErr != nil {
				return hashErr
			}
			updates["password_hash"] = string(hash)
		}
		if len(updates) > 0 {
			if err := db.Model(&host).Updates(updates).Error; err != nil {
				return err
			}
		}
	}

	if err := SeedRooms(db); err != nil {
		return fmt.Errorf("seed rooms: %w", err)
	}

	return nil
}

func randomSecret() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "ChangeMeHostPass123!"
	}
	return hex.EncodeToString(buf)
}
