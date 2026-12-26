package entity

import "github.com/google/uuid"

type EventType string

const (
	EventResponse EventType = "response"
	EventMatched  EventType = "matched"
	EventReview   EventType = "review"
)

type Event struct {
	ID     int64
	UserID uuid.UUID
	Type   EventType
	PeerID uuid.UUID
}
