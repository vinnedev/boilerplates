package helpers

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	StatusClientClosedRequest = 499
	mediaTypeJSON             = "application/json"
	fallbackErrorCode         = "error"
)

var errorCodes = map[int]string{
	http.StatusBadRequest:            "invalid_request",
	http.StatusUnauthorized:          "unauthorized",
	http.StatusForbidden:             "forbidden",
	http.StatusNotFound:              "not_found",
	http.StatusMethodNotAllowed:      "method_not_allowed",
	http.StatusConflict:              "conflict",
	http.StatusRequestEntityTooLarge: "payload_too_large",
	http.StatusUnsupportedMediaType:  "unsupported_media_type",
	http.StatusTooManyRequests:       "rate_limited",
	StatusClientClosedRequest:        "client_closed_request",
	http.StatusInternalServerError:   "internal_error",
	http.StatusServiceUnavailable:    "unavailable",
	http.StatusGatewayTimeout:        "timeout",
}

type RestError struct {
	Message string `json:"message"`
	Status  int    `json:"status"`
	Error   string `json:"error"`
}

func NewRestError(status int, message string) *RestError {
	code, known := errorCodes[status]
	if !known {
		code = fallbackErrorCode
	}

	return &RestError{Message: message, Status: status, Error: code}
}

type RequestError struct {
	Status  int
	Message string
}

func (failure *RequestError) Error() string {
	return failure.Message
}

func BadRequest(message string) *RequestError {
	return &RequestError{Status: http.StatusBadRequest, Message: message}
}

func DecodeJSON(request *http.Request, destination any) error {
	mediaType, _, mediaErr := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if mediaErr != nil || mediaType != mediaTypeJSON {
		return &RequestError{Status: http.StatusUnsupportedMediaType, Message: "content type must be application/json"}
	}

	if err := json.UnmarshalRead(request.Body, destination, json.RejectUnknownMembers(true)); err != nil {
		return decodeFailure(err)
	}

	return nil
}

func ParseID(field, raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, BadRequest("invalid " + field)
	}

	return id, nil
}

func ParseLimit(raw string, fallback, maximum int) (int, error) {
	if raw == "" {
		return fallback, nil
	}

	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > maximum {
		return 0, BadRequest(fmt.Sprintf("limit must be between 1 and %d", maximum))
	}

	return limit, nil
}

func RequireText(field, value string, maximum int) error {
	if strings.TrimFunc(value, isInvisible) == "" {
		return BadRequest(field + " is required")
	}

	if utf8.RuneCountInString(value) > maximum {
		return BadRequest(fmt.Sprintf("%s must have at most %d characters", field, maximum))
	}

	if strings.ContainsFunc(value, isDisruptive) {
		return BadRequest(field + " must not contain control characters")
	}

	return nil
}

func isInvisible(character rune) bool {
	return unicode.IsSpace(character) || unicode.In(character, unicode.Cc, unicode.Cf)
}

func isDisruptive(character rune) bool {
	return unicode.IsControl(character) || unicode.Is(unicode.Bidi_Control, character)
}

func decodeFailure(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &RequestError{Status: http.StatusRequestEntityTooLarge, Message: "request body is too large"}
	}

	return BadRequest("request body must be valid JSON with the documented fields")
}
