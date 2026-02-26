package service

import (
	"fmt"
	"math"
)

const defaultKFactor = 32.0

func CalculateElo(whiteRating, blackRating int32, result string) (newWhite, newBlack, deltaWhite, deltaBlack int32, err error) {
	var whiteScore float64
	switch result {
	case "white_win":
		whiteScore = 1.0
	case "black_win":
		whiteScore = 0.0
	case "draw":
		whiteScore = 0.5
	default:
		return 0, 0, 0, 0, fmt.Errorf("invalid result: %s", result)
	}

	blackScore := 1.0 - whiteScore

	expectedWhite := 1.0 / (1.0 + math.Pow(10.0, float64(blackRating-whiteRating)/400.0))
	expectedBlack := 1.0 / (1.0 + math.Pow(10.0, float64(whiteRating-blackRating)/400.0))

	newWhiteF := float64(whiteRating) + defaultKFactor*(whiteScore-expectedWhite)
	newBlackF := float64(blackRating) + defaultKFactor*(blackScore-expectedBlack)

	newWhite = int32(math.Round(newWhiteF))
	newBlack = int32(math.Round(newBlackF))
	deltaWhite = newWhite - whiteRating
	deltaBlack = newBlack - blackRating

	return newWhite, newBlack, deltaWhite, deltaBlack, nil
}
