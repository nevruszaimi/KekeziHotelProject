package booking

import (
	"errors"
	"sort"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

// Apply a validated listing snapshot under the same room lock as direct sales.
// Keys are scoped opaque identities. No other source's rows can be removed.
func ApplyCalendar(tx *gorm.DB, roomID uint, prefix string, incoming map[string]models.AvailabilityBlock, cancelled map[string]bool, review func([]models.AvailabilityBlock) bool) error {
	if _, err := lockRoom(tx, roomID); err != nil {
		return err
	}
	var old []models.AvailabilityBlock
	if err := tx.Where("room_id = ? AND source = ? AND external_uid LIKE ?", roomID, "booking_com", prefix+"%").Order("id").Find(&old).Error; err != nil {
		return err
	}
	var missing []models.AvailabilityBlock
	var remove []uint
	for _, b := range old {
		if _, ok := incoming[b.ExternalUID]; ok {
			continue
		}
		if !cancelled[b.ExternalUID] {
			missing = append(missing, b)
		}
		remove = append(remove, b.ID)
	}
	if len(missing) > 0 && !review(missing) {
		return errors.New("missing events require review")
	}
	if len(remove) > 0 {
		if err := tx.Where("room_id = ? AND source = ?", roomID, "booking_com").Delete(&models.AvailabilityBlock{}, remove).Error; err != nil {
			return err
		}
	}
	var blocks []models.AvailabilityBlock
	for _, b := range incoming {
		blocks = append(blocks, b)
	}
	sort.Slice(blocks, func(i, j int) bool { return blocks[i].StartDate.Before(blocks[j].StartDate) })
	// Ignore this listing's previous ranges while checking replacements.
	var previous time.Time
	for _, b := range blocks {
		if !b.StartDate.After(previous) {
			return ErrConflict
		}
		previous = b.EndDate
		end := b.EndDate.AddDate(0, 0, 1)
		if err := checkBookings(tx, roomID, b.StartDate, end, holdingStatuses(), 0); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&models.AvailabilityBlock{}).Where("room_id = ? AND start_date < ? AND end_date >= ?", roomID, end, b.StartDate).Where("source <> ? OR external_uid IS NULL OR external_uid NOT LIKE ?", "booking_com", prefix+"%").Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return ErrBlocked
		}
	}
	changed := len(remove) > 0
	existing := map[string]models.AvailabilityBlock{}
	for _, b := range old {
		existing[b.ExternalUID] = b
	}
	for _, b := range blocks {
		if prev, ok := existing[b.ExternalUID]; ok {
			if !prev.StartDate.Equal(b.StartDate) || !prev.EndDate.Equal(b.EndDate) {
				changed = true
				if err := tx.Model(&prev).Updates(map[string]any{"start_date": b.StartDate, "end_date": b.EndDate}).Error; err != nil {
					return err
				}
			}
		} else {
			changed = true
			if err := tx.Create(&b).Error; err != nil {
				return err
			}
		}
	}
	if changed {
		return notifyInventory(tx)
	}
	return nil
}

func ExportStays(db *gorm.DB, roomID uint) ([]models.Booking, error) {
	var stays []models.Booking
	err := roomBookings(db, roomID, holdingStatuses()).Select("id,check_in,check_out,updated_at").Order("check_in").Find(&stays).Error
	return stays, err
}
