package booking

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
)

var knownRoomFolders = []string{
	"Standard Double Room",
	"Superior Triple Room I",
	"Superior Triple Room II",
	"Triple Room with City View",
	"Economy Twin Room",
	"Family Suite",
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
	candidates := []string{}
	for _, catalogRoom := range catalog.DefaultRooms() {
		if room.Slug == catalogRoom.Slug {
			candidates = append(candidates, catalogRoom.Name)
			break
		}
	}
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
		return nil
	}

	dirPath := filepath.Join(baseDir, folder)
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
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
		return nil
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
	trimmedSlug := strings.TrimSpace(room.Slug)
	trimmedName := strings.TrimSpace(room.Name)

	for _, r := range catalog.DefaultRooms() {
		if (trimmedSlug != "" && strings.EqualFold(r.Slug, trimmedSlug)) ||
			(trimmedName != "" && strings.EqualFold(r.Name, trimmedName)) {
			out := make([]models.RoomAmenity, 0, len(r.Amenities))
			for _, a := range r.Amenities {
				out = append(out, models.RoomAmenity{
					RoomID: room.ID,
					Label:  a.Label,
				})
			}
			return out
		}
	}

	return []models.RoomAmenity{
		{RoomID: room.ID, Label: "Private Bathroom: Free toiletries"},
		{RoomID: room.ID, Label: "Private Bathroom: Shower"},
		{RoomID: room.ID, Label: "Private Bathroom: Toilet"},
		{RoomID: room.ID, Label: "Facilities: Air conditioning"},
		{RoomID: room.ID, Label: "Facilities: Hand sanitizer"},
		{RoomID: room.ID, Label: "Smoking: No smoking"},
	}
}

func HydrateRoomPresentation(room *models.Room) {
	if room == nil {
		return
	}
	if folderImgs := LoadFolderImagesForRoom(*room); len(folderImgs) > 0 {
		room.Images = append(room.Images, folderImgs...)
	}
	if room.Gallery != "" {
		var order []string
		if json.Unmarshal([]byte(room.Gallery), &order) == nil {
			choices := map[string]models.RoomImage{}
			for _, img := range room.Images {
				choices[img.URL] = img
			}
			room.Images = nil
			for _, url := range order {
				if image, ok := choices[url]; ok {
					room.Images = append(room.Images, image)
					delete(choices, url)
				}
			}
		}
	}
}
