package logintel

import "time"

func journalRetry() <-chan time.Time { return time.After(10 * time.Millisecond) }
