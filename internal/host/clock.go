package host

import "time"

// Clock dá a hora.
type Clock interface {
	Now() time.Time
}
