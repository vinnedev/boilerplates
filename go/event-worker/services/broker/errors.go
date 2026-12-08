package broker

import "errors"

var (
	ErrPermanent     = errors.New("permanent failure")
	ErrHandlerPanic  = errors.New("handler panic")
	ErrInvalidConfig = errors.New("invalid worker config")
)

var (
	ErrMalformedEnvelope error = permanentError("malformed envelope")
	ErrUnknownType       error = permanentError("unknown message type")
	ErrInvalidPayload    error = permanentError("invalid payload")
)

type Classifier func(error) bool

type permanentError string

func (e permanentError) Error() string {
	return string(e)
}

func (e permanentError) Is(target error) bool {
	return target == ErrPermanent
}
