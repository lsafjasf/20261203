package web

import (
	"errors"
	"time"
)

var errEmptyComment = errors.New("comment text must not be empty")

func nowUTC() time.Time {
	return time.Now().UTC()
}
