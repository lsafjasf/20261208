package httpapi

import (
	"errors"

	"nlqlineage/internal/pipeline"
)

func asBlocked(err error, target **pipeline.ErrBlocked) bool {
	return errors.As(err, target)
}
