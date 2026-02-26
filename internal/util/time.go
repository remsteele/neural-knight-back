package util

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TimeFromPG(ts pgtype.Timestamptz) time.Time {
	if !ts.Valid {
		return time.Time{}
	}
	return ts.Time.UTC()
}
