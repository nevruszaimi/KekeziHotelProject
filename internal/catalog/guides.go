package catalog

type Guide struct {
	Slug, Name, Intro, Plan, Tip, Source string
	Lat, Lon, Radius                     float64
}

func Guides() []Guide {
	return []Guide{
		{"gjirokaster-castle", "Gjirokastër Castle", "Plan a morning above the Drino valley, then walk downhill through the Old Bazaar to Hotel Kekezi.",
			"Start at the fortress entrance rather than following a map pin to the middle of the walls. Look down over the stone roofs first, then explore the galleries. The military collection gives a different view of the fortress from the open terraces. Leave time for the return walk instead of fitting it between bus connections.",
			"The climb is easier without luggage. Drop your bags at the hotel by arrangement and ask about opening times before walking up. Choose shoes with grip for the polished stone.",
			"https://gjirokastra.org/gjirokastra/things-to-dosee/", 40.0735, 20.1413, 1.2},
		{"old-bazaar", "Gjirokastër Old Bazaar", "Use the bazaar crossroads as a meeting point between the castle lanes and Hotel Kekezi. Here is a short walk for arrival day.",
			"Begin at the central junction and take one lane at a time. Look for the contrast between the shopfronts and the stone roofs above them. Return to the junction before switching lanes. If you have only an evening, linger over a coffee here and leave the uphill castle visit for daylight.",
			"Driving in? Use the hotel's marked arrival route before exploring the bazaar on foot. A pin on a pedestrian lane is a poor target for unloading bags.",
			"https://gjirokastra.org/gjirokastra/things-to-dosee/", 40.0746, 20.1393, 1},
		{"zekate-house", "Zekate House", "Visit a Gjirokastër tower house and see how the hillside shaped domestic life beyond the bazaar.",
			"Look at the twin towers from the approach, then compare the enclosed lower levels with the light in the upper reception rooms. Notice the decorated ceilings and window seats. On the way back to Hotel Kekezi, compare the house with the smaller homes along the lanes.",
			"Build in a rest on the climb. Stairs are part of this visit. Check access with the house before setting out if steps are difficult for your group.",
			"https://gjirokastra.org/gjirokastra/the-zekate-house/", 40.0745, 20.1309, 0.7},
		{"tepelene", "Tepelenë and the Vjosa valley", "Coming from the north? Break the journey to Gjirokastër with a stop near the castle above the Vjosa.",
			"Start with the river view to understand the position of Ali Pasha's fortress. Explore the outer walls from public streets. The interior includes homes, so keep doorways clear and ask before photographing residents. If daylight is short, choose the viewpoint and continue south.",
			"Before leaving Tepelenë, open the hotel arrival map while parked. Allow extra time for the final uphill streets in Gjirokastër and contact the hotel if your check-in plans change.",
			"https://akt.gov.al/en/heritage/Tepelene-Castle/", 40.295, 20.019, 5},
	}
}

func GuideBySlug(slug string) *Guide {
	for _, g := range Guides() {
		if g.Slug == slug {
			return &g
		}
	}
	return nil
}
