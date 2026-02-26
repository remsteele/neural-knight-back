package service

import (
	"fmt"
	"strings"

	"github.com/notnil/chess"

	"github.com/remington/neural-knight-back/internal/db"
)

type ChessValidator struct {
	uci chess.UCINotation
	san chess.AlgebraicNotation
}

type AppliedMove struct {
	MoveUCI string
	MoveSAN string
	FEN     string
	PGN     string
	Outcome chess.Outcome
}

func NewChessValidator() *ChessValidator {
	return &ChessValidator{}
}

func (v *ChessValidator) ValidateInitialFEN(initialFEN string) error {
	_, err := v.newGameFromInitialFEN(initialFEN)
	if err != nil {
		return fmt.Errorf("invalid initial FEN: %w", err)
	}
	return nil
}

func (v *ChessValidator) RebuildGame(initialFEN string, moves []db.GameMove) (*chess.Game, error) {
	game, err := v.newGameFromInitialFEN(initialFEN)
	if err != nil {
		return nil, err
	}

	for idx, storedMove := range moves {
		positionBefore := game.Position()
		decoded, err := v.uci.Decode(positionBefore, strings.TrimSpace(storedMove.MoveUci))
		if err != nil {
			return nil, fmt.Errorf("stored move #%d has invalid UCI: %w", idx+1, err)
		}

		canonicalSAN := v.san.Encode(positionBefore, decoded)
		if storedMove.MoveSan != "" && canonicalSAN != storedMove.MoveSan {
			return nil, fmt.Errorf("stored move #%d SAN mismatch", idx+1)
		}

		if err := game.Move(decoded); err != nil {
			return nil, fmt.Errorf("stored move #%d is illegal: %w", idx+1, err)
		}

		if storedMove.FenAfter != "" && game.Position().String() != storedMove.FenAfter {
			return nil, fmt.Errorf("stored move #%d FEN mismatch", idx+1)
		}
	}

	return game, nil
}

func (v *ChessValidator) ApplyMove(game *chess.Game, rawMove string) (AppliedMove, error) {
	moveText := strings.TrimSpace(rawMove)
	if moveText == "" {
		return AppliedMove{}, fmt.Errorf("move cannot be empty")
	}

	positionBefore := game.Position()
	decoded, err := v.uci.Decode(positionBefore, moveText)
	if err != nil {
		decoded, err = v.san.Decode(positionBefore, moveText)
		if err != nil {
			return AppliedMove{}, fmt.Errorf("could not decode move as UCI or SAN")
		}
	}

	moveUCI := v.uci.Encode(positionBefore, decoded)
	moveSAN := v.san.Encode(positionBefore, decoded)

	if err := game.Move(decoded); err != nil {
		return AppliedMove{}, fmt.Errorf("illegal move: %w", err)
	}

	return AppliedMove{
		MoveUCI: moveUCI,
		MoveSAN: moveSAN,
		FEN:     game.Position().String(),
		PGN:     strings.TrimSpace(game.String()),
		Outcome: game.Outcome(),
	}, nil
}

func (v *ChessValidator) ValidatePGN(initialFEN, rawPGN string) (string, error) {
	trimmed := strings.TrimSpace(rawPGN)
	if trimmed == "" {
		return "", fmt.Errorf("pgn cannot be empty")
	}

	options := make([]func(*chess.Game), 0, 2)
	if normalizedInitialFEN(initialFEN) != "startpos" {
		fenOption, err := chess.FEN(initialFEN)
		if err != nil {
			return "", fmt.Errorf("invalid initial FEN: %w", err)
		}
		options = append(options, fenOption)
	}

	pgnOption, err := chess.PGN(strings.NewReader(trimmed))
	if err != nil {
		return "", fmt.Errorf("invalid PGN: %w", err)
	}
	options = append(options, pgnOption)

	game := chess.NewGame(options...)
	return game.Position().String(), nil
}

func (v *ChessValidator) newGameFromInitialFEN(initialFEN string) (*chess.Game, error) {
	normalized := normalizedInitialFEN(initialFEN)
	if normalized == "startpos" {
		return chess.NewGame(), nil
	}

	fenOption, err := chess.FEN(normalized)
	if err != nil {
		return nil, err
	}

	return chess.NewGame(fenOption), nil
}

func normalizedInitialFEN(initialFEN string) string {
	trimmed := strings.TrimSpace(initialFEN)
	if trimmed == "" || strings.EqualFold(trimmed, "startpos") {
		return "startpos"
	}
	return trimmed
}
