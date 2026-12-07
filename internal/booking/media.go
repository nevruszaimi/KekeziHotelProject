package booking

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"KekeziHotelProject/internal/models"
)

var knownRoomFolders = []string{
	"Standard Double Room",
	"Superior Triple Room I",
	"Superior Triple Room II",
	"Triple Room with City View",
	"Economic Twin Room",
	"Family Suite",
}

var defaultAmenitiesByName = map[string][]string{
	"Standard Double Room": {
		"Double Bed",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
		"Flat-Screen TV",
	},
	"Superior Triple Room I": {
		"Up to 3 Guests",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
		"Seating Area",
		"Flat-Screen TV",
	},
	"Superior Triple Room II": {
		"Up to 3 Guests",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
		"Work Desk",
		"Flat-Screen TV",
	},
	"Triple Room with City View": {
		"City View",
		"Up to 3 Guests",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
	},
	"Economic Twin Room": {
		"Two Single Beds",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
		"Compact Layout",
	},
	"Family Suite": {
		"Spacious Family Layout",
		"Private Bathroom",
		"Air Conditioning",
		"Free Wi-Fi",
		"Lounge / Seating Area",
		"Flat-Screen TV",
	},
}

func isImageFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func naturalCompare(a, b string) bool {
	baseA := strings.TrimSuffix(a, filepath.Ext(a))
	baseB := strings.TrimSuffix(b, filepath.Ext(b))
	numA, errA := strconv.Atoi(baseA)
	numB, errB := strconv.Atoi(baseB)
	if errA == nil && errB == nil && numA != numB {
		return numA < numB
	}
	return strings.ToLower(a) < strings.ToLower(b)
}

func normalizeFolderKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func resolveRoomsBaseDir() string {
	candidates := []string{
		filepath.Join("web", "static", "images", "rooms"),
		filepath.Join("..", "..", "web", "static", "images", "rooms"),
	}
	for _, cand := range candidates {
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
	}
	return filepath.Join("web", "static", "images", "rooms")
}

func resolveRoomFolder(baseDir string, room models.Room) string {
	candidates := []string{strings.TrimSpace(room.Name)}
	for _, folder := range knownRoomFolders {
		if strings.EqualFold(strings.TrimSpace(room.Name), folder) ||
			strings.Contains(strings.ToLower(room.Slug), strings.ReplaceAll(strings.ToLower(folder), " ", "-")) {
			candidates = append(candidates, folder)
		}
	}

	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		fullPath := filepath.Join(baseDir, cand)
		if info, err := os.Stat(fullPath); err == nil && info.IsDir() {
			return cand
		}
	}

	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return ""
	}
	roomKey := normalizeFolderKey(room.Name)
	slugKey := normalizeFolderKey(room.Slug)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		entryKey := normalizeFolderKey(entry.Name())
		if entryKey != "" && (entryKey == roomKey || (slugKey != "" && strings.Contains(slugKey, entryKey))) {
			return entry.Name()
		}
	}
	return ""
}

func LoadFolderImagesForRoom(room models.Room) []models.RoomImage {
	baseDir := resolveRoomsBaseDir()
	folder := resolveRoomFolder(baseDir, room)
	if folder == "" {
		return room.Images
	}

	dirPath := filepath.Join(baseDir, folder)
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return room.Images
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if isImageFile(entry.Name()) {
			files = append(files, entry.Name())
		}
	}

	sort.Slice(files, func(i, j int) bool {
		return naturalCompare(files[i], files[j])
	})

	if len(files) == 0 {
		return room.Images
	}

	imgs := make([]models.RoomImage, 0, len(files))
	for idx, fileName := range files {
		encodedFolder := url.PathEscape(folder)
		encodedFile := url.PathEscape(fileName)
		imgs = append(imgs, models.RoomImage{
			RoomID:    room.ID,
			URL:       "/static/images/rooms/" + encodedFolder + "/" + encodedFile,
			Caption:   room.Name,
			SortOrder: idx + 1,
		})
	}
	return imgs
}

func DefaultAmenitiesForRoom(room models.Room) []models.RoomAmenity {
	labels, ok := defaultAmenitiesByName[strings.TrimSpace(room.Name)]
	if !ok {
		for k, v := range defaultAmenitiesByName {
			if strings.EqualFold(k, strings.TrimSpace(room.Name)) {
				labels = v
				ok = true
				break
			}
		}
	}
	if !ok {
		labels = []string{
			"Private Bathroom",
			"Air Conditioning",
			"Free Wi-Fi",
		}
	}

	out := make([]models.RoomAmenity, 0, len(labels))
	for _, lbl := range labels {
		out = append(out, models.RoomAmenity{
			RoomID: room.ID,
			Label:  lbl,
		})
	}
	return out
}

func HydrateRoomPresentation(room *models.Room) {
	if room == nil {
		return
	}
	if folderImgs := LoadFolderImagesForRoom(*room); len(folderImgs) > 0 {
		room.Images = folderImgs
	}
	if len(room.Amenities) == 0 {
		room.Amenities = DefaultAmenitiesForRoom(*room)
	}
}
