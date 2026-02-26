package service

import "testing"

func TestCalculateElo_WhiteWin(t *testing.T) {
	newWhite, newBlack, deltaWhite, deltaBlack, err := CalculateElo(1200, 1200, "white_win")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if newWhite <= 1200 {
		t.Fatalf("expected white rating to increase, got %d", newWhite)
	}
	if newBlack >= 1200 {
		t.Fatalf("expected black rating to decrease, got %d", newBlack)
	}
	if deltaWhite != -deltaBlack {
		t.Fatalf("expected symmetric deltas, got %d and %d", deltaWhite, deltaBlack)
	}
}

func TestCalculateElo_Draw(t *testing.T) {
	newWhite, newBlack, _, _, err := CalculateElo(1400, 1200, "draw")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if newWhite >= 1400 {
		t.Fatalf("expected stronger player to lose rating on draw, got %d", newWhite)
	}
	if newBlack <= 1200 {
		t.Fatalf("expected weaker player to gain rating on draw, got %d", newBlack)
	}
}

func TestCalculateElo_InvalidResult(t *testing.T) {
	_, _, _, _, err := CalculateElo(1200, 1200, "nope")
	if err == nil {
		t.Fatalf("expected error for invalid result")
	}
}
