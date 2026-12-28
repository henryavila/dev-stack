//go:build !unix

package real

import (
	"context"
	"errors"
)

func waitInput(context.Context, int) error { return errors.ErrUnsupported }

func nonblock(int) error { return errors.ErrUnsupported }

func readByte(int, []byte) (bool, error) { return false, errors.ErrUnsupported }

func flushInput(int) error { return errors.ErrUnsupported }
