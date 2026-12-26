package entity

import (
	"time"

	"github.com/google/uuid"
)

const MessageMaxLen = 500

type Response struct {
	FromID, ToID uuid.UUID
	Message      string
	CreatedAt    time.Time
	Matched      bool
}

type State string

const (
	StateNone     State = "none"
	StateIncoming State = "incoming"
	StateWaiting  State = "waiting"
	StateMatch    State = "match"
)

func (r Response) StateFor(me uuid.UUID) State {
	switch {
	case r.Matched:
		return StateMatch
	case r.ToID == me:
		return StateIncoming
	default:
		return StateWaiting
	}
}
