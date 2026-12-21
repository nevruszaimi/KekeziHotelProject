package main

import (
	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
	"errors"
	"gorm.io/gorm"
	"math"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
)

func hotelInfo(db *gorm.DB) models.Hotel {
	h := catalog.Hotel()
	if err := db.First(&h, 1).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return catalog.Hotel()
	}
	return h
}

func settings(db *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		field := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
		h := models.Hotel{ID: 1, Name: field("name"), Intro: field("intro"), Phone: field("phone"), Email: field("email"), Address: field("address"), CheckIn: field("check_in"), CheckOut: field("check_out"), Policies: field("policies")}
		for _, v := range []string{h.Name, h.Address, h.CheckIn, h.CheckOut, h.Intro, h.Policies} {
			if v == "" || len(v) > 3000 {
				http.Error(w, "Complete all required fields (maximum 3,000 bytes)", 400)
				return
			}
		}
		if len(h.Name) > 100 || len(h.Phone) > 45 || len(h.Email) > 180 || len(h.CheckIn) > 70 || len(h.CheckOut) > 70 {
			http.Error(w, "Hotel details too long", 400)
			return
		}
		if h.Email != "" {
			addr, err := mail.ParseAddress(h.Email)
			if err != nil || addr.Address != h.Email {
				http.Error(w, "Invalid email", 400)
				return
			}
		}
		lat, e := strconv.ParseFloat(field("latitude"), 64)
		lon, f := strconv.ParseFloat(field("longitude"), 64)
		if e != nil || f != nil || math.IsNaN(lat) || math.IsNaN(lon) || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
			http.Error(w, "Invalid coordinates", 400)
			return
		}
		h.Latitude = lat
		h.Longitude = lon
		if err := db.Save(&h).Error; err != nil {
			inventoryError(w, err)
			return
		}
		http.Redirect(w, r, "/host?saved=1#settings", 303)
	}
}
