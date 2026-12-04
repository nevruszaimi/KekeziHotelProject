package booking

import "KekeziHotelProject/internal/models"

func DefaultCatalogRooms() []models.Room {
	return []models.Room{
		{
			Name:        "Standard Double Room",
			Slug:        "standard-double-room",
			Description: "A quiet, well-appointed double room featuring a plush double bed, private bathroom, air conditioning, and warm traditional finishes.",
			Capacity:    2,
			NightlyRate: 65.00,
			Amenities: []models.RoomAmenity{
				{Label: "Double Bed"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			Name:        "Superior Triple Room I",
			Slug:        "superior-triple-room-1",
			Description: "Generously proportioned upper-floor room configured for up to three guests with private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    3,
			NightlyRate: 85.00,
			Amenities: []models.RoomAmenity{
				{Label: "Up to 3 Beds"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			Name:        "Superior Triple Room II",
			Slug:        "superior-triple-room-2",
			Description: "Bright, quiet triple accommodation for up to three guests with flexible sleeping arrangements, private bath, and climate control.",
			Capacity:    3,
			NightlyRate: 85.00,
			Amenities: []models.RoomAmenity{
				{Label: "Flexible Bedding"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			Name:        "Triple Room with City View",
			Slug:        "triple-room-city-view",
			Description: "Elevated room for up to three guests with views across the historic stone rooftops and valley hills.",
			Capacity:    3,
			NightlyRate: 95.00,
			Amenities: []models.RoomAmenity{
				{Label: "City View"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			Name:        "Economy Twin Room",
			Slug:        "economy-twin-room",
			Description: "Practical twin room with two separate beds for two guests, private bathroom, air conditioning, and Wi-Fi.",
			Capacity:    2,
			NightlyRate: 55.00,
			Amenities: []models.RoomAmenity{
				{Label: "Two Twin Beds"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
		{
			Name:        "Family Suite",
			Slug:        "family-suite",
			Description: "Spacious multi-bed suite accommodating up to five guests with generous living space, private bathroom, and climate control.",
			Capacity:    5,
			NightlyRate: 120.00,
			Amenities: []models.RoomAmenity{
				{Label: "Living Space"},
				{Label: "Private Bathroom"},
				{Label: "Air Conditioning"},
				{Label: "Free Wi-Fi"},
			},
		},
	}
}
