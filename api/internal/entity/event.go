package entity

import "github.com/google/uuid"

// EventType — повод, по которому бот пишет человеку (или модератору).
type EventType string

const (
	EventFirstResponse  EventType = "first_response"
	EventResponse       EventType = "response"
	EventMatched        EventType = "matched"
	EventHomeAdded      EventType = "home_added"
	EventNewPerson      EventType = "new_person"
	EventStillSearching EventType = "still_searching"
	EventReview         EventType = "review"
)

type Event struct {
	ID     int64
	UserID uuid.UUID
	Type   EventType
	PeerID uuid.UUID
}
