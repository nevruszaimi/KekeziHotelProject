package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"KekeziHotelProject/internal/models"
)

func SeedRooms(db *gorm.DB) error {
	rooms := []models.Room{
		{
			Name:        "Standard Double Room",
			Slug:        "standard-double-room",
			RoomNumber:  "101",
			Description: "A quiet, well-appointed double room featuring a plush double bed, private bathroom, air conditioning, and warm traditional finishes.",
			Capacity:    2,
			NightlyRate: 65.00,
			IsActive:    true,
		},
		{
			Name:        "Superior Triple Room I",
			Slug:        "superior-triple-room-1",
			RoomNumber:  "201",
			Description: "Generously proportioned upper-floor room configured for up to three guests with private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    3,
			NightlyRate: 85.00,
			IsActive:    true,
		},
		{
			Name:        "Superior Triple Room II",
			Slug:        "superior-triple-room-2",
			RoomNumber:  "202",
			Description: "Bright, quiet triple accommodation for up to three guests with flexible sleeping arrangements, private bath, and climate control.",
			Capacity:    3,
			NightlyRate: 85.00,
			IsActive:    true,
		},
		{
			Name:        "Triple Room with City View",
			Slug:        "triple-room-city-view",
			RoomNumber:  "203",
			Description: "Elevated room for up to three guests with views across the historic stone rooftops and valley hills.",
			Capacity:    3,
			NightlyRate: 95.00,
			IsActive:    true,
		},
		{
			Name:        "Economy Twin Room",
			Slug:        "economy-twin-room",
			RoomNumber:  "102",
			Description: "Practical twin room with two separate beds for two guests, private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    2,
			NightlyRate: 55.00,
			IsActive:    true,
		},
		{
			Name:        "Family Suite",
			Slug:        "family-suite",
			RoomNumber:  "301",
			Description: "Spacious multi-bed suite accommodating up to five guests with generous living space, private bathroom, and climate control.",
			Capacity:    5,
			NightlyRate: 120.00,
			IsActive:    true,
		},
	}

	for i := range rooms {
		err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name",
				"room_number",
				"description",
				"capacity",
				"nightly_rate",
				"is_active",
			}),
		}).Create(&rooms[i]).Error
		if err != nil {
			return fmt.Errorf("seed room %s: %w", rooms[i].Slug, err)
		}
	}

	return nil
}
