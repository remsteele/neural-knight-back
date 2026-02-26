package util

import (
	"fmt"
	"strconv"
)

type Pagination struct {
	Limit  int32
	Offset int32
}

func ParsePagination(rawLimit, rawOffset string, defaultLimit, maxLimit int32) (Pagination, error) {
	limit := defaultLimit
	offset := int32(0)

	if rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 32)
		if err != nil {
			return Pagination{}, fmt.Errorf("invalid limit")
		}
		limit = int32(parsed)
	}

	if rawOffset != "" {
		parsed, err := strconv.ParseInt(rawOffset, 10, 32)
		if err != nil {
			return Pagination{}, fmt.Errorf("invalid offset")
		}
		offset = int32(parsed)
	}

	if limit <= 0 {
		return Pagination{}, fmt.Errorf("limit must be > 0")
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		return Pagination{}, fmt.Errorf("offset must be >= 0")
	}

	return Pagination{Limit: limit, Offset: offset}, nil
}
