package catalog

import "KekeziHotelProject/internal/models"

func Hotel() models.Hotel {
	return models.Hotel{ID: 1, Name: "Hotel SS KEKEZI", Intro: "Stay in Gjirokastër’s old town, a walk from the bazaar. Explore the hillside lanes, then return to your room above the stone streets.", Address: "Rruga e Zejtarëve, Gjirokastër, Albania", Latitude: 40.074306, Longitude: 20.138139, CheckIn: "12:30 – 21:30", CheckOut: "10:30", Policies: "Your reservation is a request until accepted by the host. Please contact the hotel to discuss changes, late arrival or cancellation."}
}
