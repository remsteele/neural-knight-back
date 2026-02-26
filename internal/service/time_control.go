package service

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	defaultTimeControlRaw = "rapid_10_0"
	minBaseMinutes        = 1
	maxBaseMinutes        = 180
	maxIncrementSeconds   = 120
)

type TimeControlSpec struct {
	Canonical   string
	BaseMinutes int
	Increment   int
	BaseMs      int64
	IncrementMs int32
}

func ParseTimeControl(raw string) (TimeControlSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = defaultTimeControlRaw
	}

	normalized := strings.ToLower(strings.TrimSpace(trimmed))
	switch normalized {
	case "bullet":
		return buildTimeControlSpec("bullet", 1, 0), nil
	case "blitz":
		return buildTimeControlSpec("blitz", 3, 0), nil
	case "rapid":
		return buildTimeControlSpec("rapid", 10, 0), nil
	case "classical":
		return buildTimeControlSpec("classical", 30, 0), nil
	}

	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, "|", "+")
	normalized = strings.ReplaceAll(normalized, "/", "+")

	if strings.Count(normalized, "-") == 1 && strings.IndexFunc(normalized, unicode.IsLetter) == -1 {
		normalized = strings.ReplaceAll(normalized, "-", "+")
	} else {
		normalized = strings.ReplaceAll(normalized, "-", "_")
	}

	trimmed = normalized

	if strings.Contains(trimmed, "+") {
		return parsePlusTimeControl(trimmed)
	}

	return parseUnderscoreTimeControl(trimmed)
}

func parsePlusTimeControl(value string) (TimeControlSpec, error) {
	parts := strings.Split(value, "+")
	if len(parts) != 2 {
		return TimeControlSpec{}, fmt.Errorf("invalid time control format")
	}

	baseMinutes, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return TimeControlSpec{}, fmt.Errorf("invalid base minutes")
	}
	incrementSeconds, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return TimeControlSpec{}, fmt.Errorf("invalid increment seconds")
	}

	if err := validateClockBounds(baseMinutes, incrementSeconds); err != nil {
		return TimeControlSpec{}, err
	}

	prefix := inferTimeControlPrefix(baseMinutes)
	return buildTimeControlSpec(prefix, baseMinutes, incrementSeconds), nil
}

func parseUnderscoreTimeControl(value string) (TimeControlSpec, error) {
	parts := strings.Split(value, "_")
	if len(parts) != 3 {
		return TimeControlSpec{}, fmt.Errorf("time control must look like rapid_10_0 or 10+5")
	}

	prefix := strings.ToLower(strings.TrimSpace(parts[0]))
	if prefix == "" {
		return TimeControlSpec{}, fmt.Errorf("missing time control category")
	}
	for _, r := range prefix {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return TimeControlSpec{}, fmt.Errorf("invalid time control category")
		}
	}

	baseMinutes, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return TimeControlSpec{}, fmt.Errorf("invalid base minutes")
	}
	incrementSeconds, err := strconv.Atoi(strings.TrimSpace(parts[2]))
	if err != nil {
		return TimeControlSpec{}, fmt.Errorf("invalid increment seconds")
	}

	if err := validateClockBounds(baseMinutes, incrementSeconds); err != nil {
		return TimeControlSpec{}, err
	}

	return buildTimeControlSpec(prefix, baseMinutes, incrementSeconds), nil
}

func validateClockBounds(baseMinutes, incrementSeconds int) error {
	if baseMinutes < minBaseMinutes || baseMinutes > maxBaseMinutes {
		return fmt.Errorf("base minutes must be between %d and %d", minBaseMinutes, maxBaseMinutes)
	}
	if incrementSeconds < 0 || incrementSeconds > maxIncrementSeconds {
		return fmt.Errorf("increment seconds must be between 0 and %d", maxIncrementSeconds)
	}
	return nil
}

func buildTimeControlSpec(prefix string, baseMinutes, incrementSeconds int) TimeControlSpec {
	return TimeControlSpec{
		Canonical:   fmt.Sprintf("%s_%d_%d", prefix, baseMinutes, incrementSeconds),
		BaseMinutes: baseMinutes,
		Increment:   incrementSeconds,
		BaseMs:      int64(baseMinutes) * 60 * 1000,
		IncrementMs: int32(incrementSeconds * 1000),
	}
}

func inferTimeControlPrefix(baseMinutes int) string {
	switch {
	case baseMinutes <= 2:
		return "bullet"
	case baseMinutes <= 5:
		return "blitz"
	case baseMinutes <= 15:
		return "rapid"
	default:
		return "classical"
	}
}
