package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
)

func SeedRooms(db *gorm.DB) error {
	rooms := catalog.DefaultRooms()

	for i := range rooms {
		var existing models.Room
		if err := db.Where("slug = ?", rooms[i].Slug).First(&existing).Error; err == nil {
			continue
		}

		room := rooms[i]
		room.Amenities = nil
		room.Images = nil
		room.OccupancyRates = nil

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
		}).Create(&room).Error
		if err != nil {
			return fmt.Errorf("seed room %s: %w", room.Slug, err)
		}

		var persisted models.Room
		if err := db.Where("slug = ?", room.Slug).First(&persisted).Error; err != nil {
			return fmt.Errorf("load seeded room %s: %w", room.Slug, err)
		}

		if err := db.Where("room_id = ?", persisted.ID).Delete(&models.RoomAmenity{}).Error; err != nil {
			return fmt.Errorf("clear amenities for %s: %w", room.Slug, err)
		}

		if len(rooms[i].Amenities) > 0 {
			amenities := make([]models.RoomAmenity, len(rooms[i].Amenities))
			for idx, a := range rooms[i].Amenities {
				amenities[idx] = models.RoomAmenity{
					RoomID: persisted.ID,
					Label:  a.Label,
				}
			}
			if err := db.Create(&amenities).Error; err != nil {
				return fmt.Errorf("seed amenities for %s: %w", room.Slug, err)
			}
		}

		if err := db.Where("room_id = ?", persisted.ID).Delete(&models.RoomOccupancyRate{}).Error; err != nil {
			return fmt.Errorf("clear occupancy rates for %s: %w", room.Slug, err)
		}

		if len(rooms[i].OccupancyRates) > 0 {
			rates := make([]models.RoomOccupancyRate, len(rooms[i].OccupancyRates))
			for idx, r := range rooms[i].OccupancyRates {
				rates[idx] = models.RoomOccupancyRate{
					RoomID:      persisted.ID,
					Guests:      r.Guests,
					NightlyRate: r.NightlyRate,
				}
			}
			if err := db.Create(&rates).Error; err != nil {
				return fmt.Errorf("seed occupancy rates for %s: %w", room.Slug, err)
			}
		}
	}

	return nil
}
