//go:build !unix

package real

import (
	"context"
	"errors"
)

func waitInput(context.Context, int) error { return errors.ErrUnsupported }
