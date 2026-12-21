package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
)

func SeedRooms(db *gorm.DB) error {
	return db.Transaction(seedMissingRooms)
}

func seedMissingRooms(db *gorm.DB) error {
	rooms := catalog.DefaultRooms()

	for i := range rooms {
		room := rooms[i]
		var n int64
		if err := db.Model(&models.Room{}).Where("slug = ?", room.Slug).Count(&n).Error; err != nil {
			return err
		}
		if n != 0 {
			continue
		}
		room.Amenities = nil
		room.Images = nil
		room.OccupancyRates = nil

		result := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slug"}}, DoNothing: true}).Create(&room)
		if result.Error != nil {
			return fmt.Errorf("seed room %s: %w", room.Slug, result.Error)
		}
		if result.RowsAffected == 0 {
			continue
		}
		persisted := room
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
