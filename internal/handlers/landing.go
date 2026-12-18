package handlers

import (
	"html/template"
	"net/http"
	"strings"

	"kigalisafaritaxi/internal/models"
	"kigalisafaritaxi/internal/web"
)

const (
	pageAirportTransfers = "airport_transfers"
	pagePrivateTaxi      = "private_taxi"
	pageSafariTransfers  = "safari_transfers"
	pageCityTours        = "city_tours"
)

// landingPage describes a single SEO service page: its route, template,
// metadata, structured-data subject and the FAQs rendered on the page.
type landingPage struct {
	slug        string
	template    string
	crumb       string
	title       string
	description string
	serviceName string
	serviceType string
	serviceDesc string
	faqs        []models.FAQ
}

var landingPages = []landingPage{
	{
		slug:        "airport-transfers-kigali",
		template:    pageAirportTransfers,
		crumb:       "Airport Transfers",
		title:       "Airport Transfers Kigali 24/7 | Kigali Safari Taxi",
		description: "Private airport transfers to and from Kigali International Airport (KGL), 24/7. Share your flight details and get a clear quote before you travel.",
		serviceName: "Kigali Airport Transfers",
		serviceType: "Airport Transfer",
		serviceDesc: "Private airport pickup and drop-off transfers between Kigali International Airport and destinations in Kigali and across Rwanda, available 24/7.",
		faqs: []models.FAQ{
			{
				Question: "How do I book an airport transfer in Kigali?",
				Answer:   "Send us a booking request with your arrival or departure date, flight number, passenger count and destination in Kigali or elsewhere in Rwanda. Our team will contact you to confirm availability, the pickup point and a clear price before your journey.",
			},
			{
				Question: "Do you provide airport pickups late at night or early in the morning?",
				Answer:   "Yes. Our airport transfer service runs 24 hours a day, seven days a week, including early-morning departures, late-night arrivals and weekends. For very early flights, send your request as far ahead as possible so we can confirm the details.",
			},
			{
				Question: "What should I do if my flight is delayed?",
				Answer:   "Include your flight number in the booking notes so we can follow the arrival. If your plans change, message us on WhatsApp or call +250 788 474 424 as soon as you know, and we will do our best to adjust the pickup with you.",
			},
			{
				Question: "How much does a Kigali airport transfer cost?",
				Answer:   "The price depends on your destination, the number of passengers, luggage and the time of day. We confirm a clear quote with you directly after reviewing your request. Submitting the form does not commit you to a booking until our team confirms the details.",
			},
			{
				Question: "Can you take me from Kigali International Airport to a safari destination?",
				Answer:   "Yes. We offer private road transfers from Kigali International Airport to Musanze, Volcanoes National Park, Akagera National Park, Lake Kivu, Nyungwe and other destinations across Rwanda. Park permits, guides and accommodation are arranged separately.",
			},
			{
				Question: "Where will I meet my driver at the airport?",
				Answer:   "Our team will agree the pickup point with you when confirming your transfer and share the driver's contact details. Sharing your flight number and arrival time helps us coordinate a smooth pickup.",
			},
		},
	},
	{
		slug:        "private-taxi-kigali",
		template:    pagePrivateTaxi,
		crumb:       "Private Taxi",
		title:       "Private Taxi Kigali & Private Driver | Kigali Safari Taxi",
		description: "Book a private taxi in Kigali with a professional local driver. City rides, full-day hire and intercity trips across Rwanda — available 24/7.",
		serviceName: "Private Taxi Kigali",
		serviceType: "Private Taxi",
		serviceDesc: "Private taxi and private driver service in Kigali and across Rwanda for city rides, full-day hire, business trips and intercity journeys.",
		faqs: []models.FAQ{
			{
				Question: "How do I book a private taxi in Kigali?",
				Answer:   "Send a booking request with your pickup point, destination, date, time and number of passengers. Our team will reply by phone, WhatsApp or email to confirm availability, the itinerary and a clear price.",
			},
			{
				Question: "Can I hire a private taxi for a full day or multiple stops?",
				Answer:   "Yes. Tell us your planned stops and how long you need the vehicle in the additional details field. We will confirm the schedule, waiting time and price with you before your day out.",
			},
			{
				Question: "Do you provide private taxis outside Kigali?",
				Answer:   "Yes. We provide private road transportation across Rwanda, including Musanze, Lake Kivu, Akagera National Park, Volcanoes National Park, Nyungwe and other destinations. Share your route and dates so we can plan the journey with you.",
			},
			{
				Question: "Is your private taxi service available 24/7?",
				Answer:   "Yes. Our team operates around the clock, every day of the week. Just send your request as early as possible for early-morning or late-night trips so we can confirm the arrangement.",
			},
			{
				Question: "How is the price of a private taxi calculated?",
				Answer:   "Pricing depends on your route, travel time, number of stops, passengers and luggage. After you send a request, our team reviews the details and confirms a clear quote before you travel.",
			},
			{
				Question: "Can I book a round trip or keep the driver waiting while I attend a meeting?",
				Answer:   "Yes. Tell us about waiting time and any return journey in your request. We will confirm whether the arrangement is available and include it in the price we agree with you.",
			},
		},
	},
	{
		slug:        "safari-transfers-rwanda",
		template:    pageSafariTransfers,
		crumb:       "Safari Transfers",
		title:       "Safari Transfers Rwanda | Kigali Safari Taxi 24/7",
		description: "Private safari transfers across Rwanda to Akagera, Volcanoes National Park, Nyungwe, Lake Kivu and Musanze. Comfortable road transport, 24/7.",
		serviceName: "Rwanda Safari Transfers",
		serviceType: "Safari Transfer",
		serviceDesc: "Private road transportation from Kigali and across Rwanda to Akagera, Volcanoes National Park, Nyungwe, Lake Kivu and Musanze.",
		faqs: []models.FAQ{
			{
				Question: "Do you provide safari transfers to Akagera National Park?",
				Answer:   "Yes. We provide private road transportation from Kigali and other locations to Akagera National Park in eastern Rwanda. Share your pickup point, date and number of travellers so we can confirm the details.",
			},
			{
				Question: "Can you take me to Volcanoes National Park or Nyungwe?",
				Answer:   "Yes. We travel to Volcanoes National Park and Musanze in the north, Nyungwe National Park in the south-west, Lake Kivu in the west and other destinations across Rwanda.",
			},
			{
				Question: "Is a safari permit or guided tour included?",
				Answer:   "No. We focus on the journey: private road transportation with a professional local driver. Park permits, guided tours, meals and accommodation are arranged separately, and we are happy to time your transfer around your itinerary.",
			},
			{
				Question: "Can you plan a multi-day safari route?",
				Answer:   "Yes. Send your planned route, dates and stops in the booking request. Our team will review the itinerary with you and confirm availability and a clear price before you travel.",
			},
			{
				Question: "Can you pick me up from Kigali International Airport and drive me to a national park?",
				Answer:   "Yes. Include your flight number, arrival time and final destination in the notes so we can coordinate your airport pickup and onward safari transfer as one journey.",
			},
			{
				Question: "How do I get a price for a safari transfer?",
				Answer:   "Submit the booking request form with your route and travel dates. Our team will contact you directly to confirm the vehicle, availability and price. The form is a request, not a confirmed booking.",
			},
		},
	},
	{
		slug:        "kigali-city-tours",
		template:    pageCityTours,
		crumb:       "Kigali City Tours",
		title:       "Kigali City Tours & Private Driver | Kigali Safari Taxi",
		description: "Explore Kigali with a private driver: sightseeing, markets, memorials, museums and local food at your own pace. Private city tour transport, 24/7.",
		serviceName: "Kigali City Tours",
		serviceType: "City Tour",
		serviceDesc: "Private driver and vehicle for customised Kigali city tours, sightseeing, markets, museums and cultural stops on your schedule.",
		faqs: []models.FAQ{
			{
				Question: "What is included in a Kigali city tour?",
				Answer:   "We provide a private vehicle and a professional local driver for your chosen itinerary. Entrance fees, museum tickets, meals and refreshments are paid separately. Our team will help you plan a route that fits your interests and time.",
			},
			{
				Question: "Can I customise my Kigali city tour itinerary?",
				Answer:   "Yes. Tell us which places you would like to see — markets, memorials, museums, viewpoints, cafés or neighbourhoods — and how long you want to spend at each stop. We will confirm a route and timing that works for you.",
			},
			{
				Question: "How long does a Kigali city tour take?",
				Answer:   "You can book a half-day or a full-day tour, or a shorter transfer between specific stops. Share your preferred start time and duration in the request and we will confirm the plan with you.",
			},
			{
				Question: "Can I visit the Kigali Genocide Memorial on a city tour?",
				Answer:   "Yes. The Kigali Genocide Memorial can be included as a stop on your itinerary. Opening hours and visitor guidelines apply, and our driver will coordinate the drop-off and pickup time with you.",
			},
			{
				Question: "Do you offer city tours for families or groups?",
				Answer:   "Yes. Our city tours are private, so you travel with your own group. Tell us the number of passengers and any luggage or accessibility needs so we can recommend a suitable vehicle.",
			},
			{
				Question: "Can you combine a city tour with an airport transfer?",
				Answer:   "Yes. Share your flight details and how much time you would like in the city. We can discuss a plan that fits your arrival or departure schedule and confirm everything with you in advance.",
			},
		},
	},
}

// renderLanding serves one of the dedicated service landing pages.
func (h *Handlers) renderLanding(w http.ResponseWriter, r *http.Request, landing landingPage) {
	data := h.pageDataFor(r, landing.template, "/"+landing.slug, landing.title, landing.description)
	data.FAQs = landing.faqs
	if schema, err := h.landingSchema(landing); err == nil {
		data.JSONLD = schema
	} else {
		h.logger.Error("build landing structured data", "page", landing.template, "error", err)
	}
	if err := h.renderer.RenderPage(w, landing.template, data); err != nil {
		h.logger.Error("render landing page", "page", landing.template, "error", err)
	}
}

// landingSchema returns JSON-LD for a landing page: the shared business node,
// the specific Service offered, a breadcrumb trail and the page FAQs.
func (h *Handlers) landingSchema(landing landingPage) (template.JS, error) {
	site := strings.TrimRight(h.cfg.SiteURL, "/")
	pageURL := site + "/" + landing.slug

	graph := []any{
		h.businessSchema(site),
		map[string]any{
			"@type":       "Service",
			"@id":         pageURL + "#service",
			"name":        landing.serviceName,
			"serviceType": landing.serviceType,
			"description": landing.serviceDesc,
			"url":         pageURL,
			"provider":    map[string]any{"@id": site + "/#business"},
			"areaServed": []any{
				map[string]any{"@type": "City", "name": "Kigali"},
				map[string]any{"@type": "Country", "name": "Rwanda"},
			},
			"hoursAvailable": map[string]any{
				"@type":     "OpeningHoursSpecification",
				"dayOfWeek": []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
				"opens":     "00:00",
				"closes":    "23:59",
			},
		},
		map[string]any{
			"@type": "BreadcrumbList",
			"@id":   pageURL + "#breadcrumb",
			"itemListElement": []any{
				map[string]any{"@type": "ListItem", "position": 1, "name": "Home", "item": site + "/"},
				map[string]any{"@type": "ListItem", "position": 2, "name": landing.crumb, "item": pageURL},
			},
		},
		map[string]any{
			"@type":      "FAQPage",
			"@id":        pageURL + "#faq",
			"mainEntity": faqSchemaItems(landing.faqs),
		},
	}

	return web.JSONLD(map[string]any{
		"@context": "https://schema.org",
		"@graph":   graph,
	})
}
