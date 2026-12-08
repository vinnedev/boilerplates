package item

import "errors"

var (
	ErrInvalidItem  = errors.New("invalid item")
	ErrItemNotFound = errors.New("item not found")
	ErrStaleItem    = errors.New("stale item")
)

var permanentErrors = []error{
	ErrInvalidItem,
}

func IsPermanent(err error) bool {
	for _, permanent := range permanentErrors {
		if errors.Is(err, permanent) {
			return true
		}
	}

	return false
}
