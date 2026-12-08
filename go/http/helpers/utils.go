package helpers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

const internalErrorMessage = "internal server error"

type Failure struct {
	Cause   error
	Status  int
	Message string
}

var transportFailures = []Failure{
	{Cause: context.DeadlineExceeded, Status: http.StatusGatewayTimeout, Message: "request timed out"},
	{Cause: context.Canceled, Status: StatusClientClosedRequest, Message: "client closed request"},
}

var failureLevels = map[int]slog.Level{
	StatusClientClosedRequest: slog.LevelInfo,
}

func RespondJSON(writer http.ResponseWriter, request *http.Request, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		slog.ErrorContext(request.Context(), "marshal JSON response", slog.String("error", err.Error()))

		status = http.StatusInternalServerError
		body = internalErrorBody()
	}

	writer.Header().Set("Content-Type", mediaTypeJSON)
	writer.WriteHeader(status)

	if _, err := writer.Write(body); err != nil {
		slog.DebugContext(request.Context(), "write JSON response", slog.String("error", err.Error()))
	}
}

func RespondError(writer http.ResponseWriter, request *http.Request, status int, message string) {
	RespondJSON(writer, request, status, NewRestError(status, message))
}

func RespondFailure(writer http.ResponseWriter, request *http.Request, err error, known ...Failure) {
	var rejected *RequestError
	if errors.As(err, &rejected) {
		RespondError(writer, request, rejected.Status, rejected.Message)

		return
	}

	if failure, found := matchFailure(err, known); found {
		RespondError(writer, request, failure.Status, failure.Message)

		return
	}

	failure, found := matchFailure(err, transportFailures)
	if !found {
		failure = Failure{Status: http.StatusInternalServerError, Message: internalErrorMessage}
	}

	level, listed := failureLevels[failure.Status]
	if !listed {
		level = slog.LevelError
	}

	slog.LogAttrs(request.Context(), level, "request failed",
		slog.Int("status", failure.Status),
		slog.String("error", err.Error()),
	)

	RespondError(writer, request, failure.Status, failure.Message)
}

func matchFailure(err error, candidates []Failure) (Failure, bool) {
	for _, candidate := range candidates {
		if errors.Is(err, candidate.Cause) {
			return candidate, true
		}
	}

	return Failure{}, false
}

func internalErrorBody() []byte {
	body, err := json.Marshal(NewRestError(http.StatusInternalServerError, internalErrorMessage))
	if err != nil {
		return []byte(`{}`)
	}

	return body
}
