package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrDatabaseBusy = errors.New("database transaction admission timed out")

type databaseLimits struct {
	acquire   time.Duration
	admission time.Duration
}

func (p databaseLimits) normalized() databaseLimits {
	if p.acquire <= 0 {
		p.acquire = 5 * time.Second
	}
	if p.admission <= 0 {
		p.admission = 5 * time.Second
	}
	return p
}

func databaseLimitsFromEnv() (databaseLimits, error) {
	p := databaseLimits{}.normalized()
	for _, item := range []struct {
		key    string
		target *time.Duration
	}{{"NOC_DATABASE_ACQUIRE_TIMEOUT", &p.acquire}, {"NOC_DATABASE_ADMISSION_TIMEOUT", &p.admission}} {
		if raw := os.Getenv(item.key); raw != "" {
			value, err := time.ParseDuration(raw)
			if err != nil || value < 100*time.Millisecond || value > 5*time.Minute {
				return databaseLimits{}, fmt.Errorf("invalid %s: use a duration between 100ms and 5m", item.key)
			}
			*item.target = value
		}
	}
	return p, nil
}

// Distinguish our setup budget from a shorter caller deadline. Never replace
// unrelated SQL/domain errors just because a deadline expired at the same time.
func databaseAdmissionError(parent, bounded context.Context, err error) error {
	if err == nil {
		return nil
	}
	cancellation := errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "57014" && bounded.Err() != nil {
		cancellation = true
	}
	if !cancellation {
		return err
	}
	if parent.Err() != nil {
		return parent.Err()
	}
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrDatabaseBusy, context.DeadlineExceeded)
	}
	return err
}
