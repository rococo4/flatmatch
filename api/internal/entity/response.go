package entity

import (
	"time"

	"github.com/google/uuid"
)

const MessageMaxLen = 500

// Response — отклик. На пару людей он один, мэтч — это отклик, на который
// ответили согласием.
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

// StateFor — чем отклик является для одного из двоих.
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
