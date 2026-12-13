// Package auction contains the service-independent rules for auction state.
package auction

import (
	"errors"
	"time"
)

var (
	ErrInvalidBid = errors.New("bid and bidder must be positive")
	ErrBidTooLow  = errors.New("bid must exceed the current bid")
	ErrEnded      = errors.New("auction has ended")
)

// State is the part of an auction that changes when a bid is placed.
type State struct {
	CurrentBid int
	WinnerID   int
	EndsAt     time.Time
}

// PlaceBid returns the next state, leaving the original unchanged on failure.
// A zero EndsAt is treated as an auction without a known deadline, which keeps
// older active auctions usable while they are being phased out.
func (s State) PlaceBid(amount, bidderID int, now time.Time) (State, error) {
	if amount <= 0 || bidderID <= 0 {
		return s, ErrInvalidBid
	}
	if !s.EndsAt.IsZero() && !now.Before(s.EndsAt) {
		return s, ErrEnded
	}
	if amount <= s.CurrentBid {
		return s, ErrBidTooLow
	}
	s.CurrentBid = amount
	s.WinnerID = bidderID
	return s, nil
}

// Remaining returns time until the deadline, clamped at zero. A zero deadline
// returns -1 to mean that no deadline is available.
func (s State) Remaining(now time.Time) time.Duration {
	if s.EndsAt.IsZero() {
		return -1
	}
	remaining := s.EndsAt.Sub(now)
	if remaining < 0 {
		return 0
	}
	return remaining
}
