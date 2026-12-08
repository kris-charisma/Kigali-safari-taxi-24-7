package models

import "time"

// BookingRequest represents a website enquiry. It is not a confirmed booking
// until the operations team has reviewed availability and pricing.
type BookingRequest struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	Pickup        string    `json:"pickup"`
	Destination   string    `json:"destination"`
	PickupDate    string    `json:"pickup_date"`
	PickupTime    string    `json:"pickup_time"`
	PickupAt      time.Time `json:"pickup_at"`
	Passengers    int       `json:"passengers"`
	ServiceType   string    `json:"service_type"`
	FullName      string    `json:"full_name"`
	Phone         string    `json:"phone"`
	Email         string    `json:"email,omitempty"`
	Details       string    `json:"details,omitempty"`
	Source        string    `json:"source"`
	SchemaVersion int       `json:"schema_version"`
}

// ServiceTypes is the canonical list used by both validation and presentation.
var ServiceTypes = []string{
	"Airport Transfer",
	"Private Taxi",
	"City Tour",
	"Safari Transfer",
	"Hotel Transfer",
	"Custom Journey",
}

// FAQ is shared by the rendered page and the FAQPage structured data.
type FAQ struct {
	Question string
	Answer   string
}

// Testimonial can be populated with genuine, permissioned guest feedback.
// The public page deliberately renders a transparent placeholder while this
// slice is empty; no review is fabricated by the application.
type Testimonial struct {
	Quote   string
	Name    string
	Context string
	Source  string
}

// FAQs contains the public support content used across the page and schema.
var FAQs = []FAQ{
	{
		Question: "Do you provide airport transfers in Kigali?",
		Answer:   "Yes. We provide private pickups and drop-offs at Kigali International Airport. Share your arrival time and flight number in the booking notes, and our team will confirm the arrangements with you directly.",
	},
	{
		Question: "Are your transportation services available 24/7?",
		Answer:   "Yes. Our team operates around the clock, seven days a week. For early-morning or late-night journeys, send your request as early as possible so we can confirm the details.",
	},
	{
		Question: "Can I book a private taxi for a full day?",
		Answer:   "Yes. Tell us your planned stops and the amount of time you need the vehicle in the additional details field. We will confirm availability, the itinerary and pricing before your journey.",
	},
	{
		Question: "Do you provide transportation to Rwanda's national parks?",
		Answer:   "Yes. We provide private road transportation to Akagera, Volcanoes National Park, Nyungwe, Lake Kivu, Musanze and other destinations across Rwanda. We do not sell park permits, guided tours or accommodation; our focus is the journey.",
	},
	{
		Question: "How do I confirm my booking and price?",
		Answer:   "Submitting the form creates a booking request, not a confirmed ride. Our team will contact you by phone, WhatsApp or email to confirm availability and provide a clear quote. Your journey is confirmed only after you hear from us.",
	},
	{
		Question: "What should I include in my request?",
		Answer:   "Please share your pickup point, destination, date, time, passenger count and any luggage or accessibility needs. If you are arriving by air, include your flight number in the additional details field.",
	},
	{
		Question: "How can I contact Kigali Safari Taxi 24/7?",
		Answer:   "Call or WhatsApp +250 788 474 424, or email kigalisafari.taxi@gmail.com. You can also use the booking request form and our team will get back to you.",
	},
}
