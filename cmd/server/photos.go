package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Decode and re-encode. Uploaded filenames and embedded metadata never become paths.
func photo(f *multipart.FileHeader) ([]byte, error) {
	if f.Size > 8<<20 {
		return nil, booking.ErrInvalid
	}
	file, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	config, format, err := image.DecodeConfig(file)
	if err != nil || format != "jpeg" && format != "png" || config.Width < 1 || config.Height < 1 || config.Width > 8000 || config.Height > 8000 || config.Width*config.Height > 16000000 {
		return nil, booking.ErrInvalid
	}
	if _, err = file.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, booking.ErrInvalid
	}
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gallery(db *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		var files [][]byte
		if strings.HasSuffix(r.URL.Path, "/images") {
			r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
			if r.ParseMultipartForm(20<<20) != nil {
				http.Error(w, "Maximum upload is 20 MB", 413)
				return
			}
			list := r.MultipartForm.File["images"]
			if len(list) == 0 || len(list) > 8 {
				http.Error(w, "Choose 1 to 8 photos", 400)
				return
			}
			for _, f := range list {
				data, err := photo(f)
				if err != nil {
					http.Error(w, "Use a JPEG or PNG, up to 8 MB and 16 megapixels", 400)
					return
				}
				files = append(files, data)
			}
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			var room models.Room
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("slug=?", slug).First(&room).Error; err != nil {
				return err
			}
			if err := tx.Omit("Data").Where("room_id=?", room.ID).Order("sort_order,id").Find(&room.Images).Error; err != nil {
				return err
			}
			booking.HydrateRoomPresentation(&room)
			urls := []string{}
			for _, img := range room.Images {
				urls = append(urls, img.URL)
			}
			switch {
			case len(files) > 0:
				for _, data := range files {
					img := models.RoomImage{RoomID: room.ID, Data: data, ContentType: "image/jpeg"}
					if err := tx.Create(&img).Error; err != nil {
						return err
					}
					path := fmt.Sprintf("/api/room-images/%d", img.ID)
					if err := tx.Model(&img).Update("url", path).Error; err != nil {
						return err
					}
					urls = append(urls, path)
				}
			case r.PostFormValue("action") == "restore":
				for _, img := range booking.LoadFolderImagesForRoom(room) {
					if !slices.Contains(urls, img.URL) {
						urls = append(urls, img.URL)
					}
				}
			default:
				path := r.PostFormValue("photo")
				action := r.PostFormValue("action")
				if id := r.PathValue("imageID"); id != "" {
					n, err := strconv.ParseUint(id, 10, 64)
					if err != nil || n == 0 {
						return booking.ErrInvalid
					}
					path = "/api/room-images/" + id
					action = "remove"
				}
				i := slices.Index(urls, path)
				if i < 0 {
					return gorm.ErrRecordNotFound
				}
				switch action {
				case "main":
					urls = append([]string{path}, slices.Delete(urls, i, i+1)...)
				case "up":
					if i > 0 {
						urls[i], urls[i-1] = urls[i-1], urls[i]
					}
				case "down":
					if i+1 < len(urls) {
						urls[i], urls[i+1] = urls[i+1], urls[i]
					}
				case "remove":
					img := room.Images[i]
					if img.ID != 0 {
						var refs int64
						if err := tx.Model(&models.RoomImage{}).Where("url=? AND id<>?", path, img.ID).Count(&refs).Error; err != nil {
							return err
						}
						if refs == 0 {
							if err := tx.Where("room_id=? AND id=?", room.ID, img.ID).Delete(&models.RoomImage{}).Error; err != nil {
								return err
							}
						}
					}
					urls = slices.Delete(urls, i, i+1)
				default:
					return booking.ErrInvalid
				}
			}
			encoded, err := json.Marshal(urls)
			if err != nil {
				return err
			}
			return tx.Model(&room).Update("gallery", string(encoded)).Error
		})
		if err != nil {
			inventoryError(w, err)
			return
		}
		http.Redirect(w, r, "/host/rooms/"+slug+"/edit?saved=1#photos", 303)
	}
}
