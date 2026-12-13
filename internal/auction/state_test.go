package auction

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestPlaceBidUpdatesBidAndWinner(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	state := State{CurrentBid: 100, WinnerID: 1, EndsAt: now.Add(time.Minute)}

	next, err := state.PlaceBid(125, 2, now)
	if err != nil {
		t.Fatalf("PlaceBid returned error: %v", err)
	}
	if next.CurrentBid != 125 || next.WinnerID != 2 {
		t.Fatalf("next state = %+v, want bid 125 and winner 2", next)
	}
	if state.CurrentBid != 100 || state.WinnerID != 1 {
		t.Fatalf("PlaceBid mutated original state: %+v", state)
	}
}

func TestPlaceBidRejectsInvalidLowAndExpiredBids(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	state := State{CurrentBid: 100, WinnerID: 1, EndsAt: now.Add(time.Minute)}
	tests := []struct {
		name     string
		amount   int
		bidderID int
		now      time.Time
		wantErr  error
	}{
		{name: "zero amount", amount: 0, bidderID: 2, now: now, wantErr: ErrInvalidBid},
		{name: "zero bidder", amount: 125, bidderID: 0, now: now, wantErr: ErrInvalidBid},
		{name: "equal bid", amount: 100, bidderID: 2, now: now, wantErr: ErrBidTooLow},
		{name: "lower bid", amount: 99, bidderID: 2, now: now, wantErr: ErrBidTooLow},
		{name: "deadline reached", amount: 125, bidderID: 2, now: state.EndsAt, wantErr: ErrEnded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := state.PlaceBid(tt.amount, tt.bidderID, tt.now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestPlaceBidWithoutDeadline(t *testing.T) {
	state := State{CurrentBid: 10, WinnerID: 1}
	next, err := state.PlaceBid(11, 2, time.Now())
	if err != nil {
		t.Fatalf("PlaceBid returned error for legacy no-deadline state: %v", err)
	}
	if next.CurrentBid != 11 || next.WinnerID != 2 {
		t.Fatalf("next state = %+v, want bid 11 and winner 2", next)
	}
	if got := state.Remaining(time.Now()); got != -1 {
		t.Fatalf("Remaining = %s, want -1 for unknown deadline", got)
	}
}

func TestConcurrentBidsKeepTheHighestOffer(t *testing.T) {
	now := time.Now()
	state := State{CurrentBid: 0, EndsAt: now.Add(time.Minute)}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for amount := 1; amount <= 100; amount++ {
		amount := amount
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			next, err := state.PlaceBid(amount, amount, now)
			if err == nil {
				state = next
			} else if !errors.Is(err, ErrBidTooLow) {
				t.Errorf("PlaceBid(%d) returned unexpected error: %v", amount, err)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if state.CurrentBid != 100 || state.WinnerID != 100 {
		t.Fatalf("final state = %+v, want bid and winner 100", state)
	}
}
