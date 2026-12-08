package helpers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/helpers"
)

var errKnown = errors.New("known failure")

func TestRespondJSON(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		value      any
		wantStatus int
		wantBody   string
	}{
		{
			name:       "object",
			status:     http.StatusCreated,
			value:      map[string]int{"id": 7},
			wantStatus: http.StatusCreated,
			wantBody:   `{"id":7}`,
		},
		{
			name:       "unmarshalable_value",
			status:     http.StatusOK,
			value:      make(chan int),
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"message":"internal server error","status":500,"error":"internal_error"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

			helpers.RespondJSON(recorder, request, tt.status, tt.value)

			if recorder.Code != tt.wantStatus {
				t.Errorf("RespondJSON() status = %d, want %d", recorder.Code, tt.wantStatus)
			}

			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("RespondJSON() content type = %q, want %q", got, "application/json")
			}

			if got := recorder.Body.String(); got != tt.wantBody {
				t.Errorf("RespondJSON() body = %s, want %s", got, tt.wantBody)
			}
		})
	}
}

func TestRespondError(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		message string
		want    helpers.RestError
	}{
		{
			name:    "bad_request",
			status:  http.StatusBadRequest,
			message: "invalid item ID",
			want:    helpers.RestError{Message: "invalid item ID", Status: http.StatusBadRequest, Error: "invalid_request"},
		},
		{
			name:    "not_found",
			status:  http.StatusNotFound,
			message: "item not found",
			want:    helpers.RestError{Message: "item not found", Status: http.StatusNotFound, Error: "not_found"},
		},
		{
			name:    "unlisted_status",
			status:  http.StatusTeapot,
			message: "short and stout",
			want:    helpers.RestError{Message: "short and stout", Status: http.StatusTeapot, Error: "error"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

			helpers.RespondError(recorder, request, tt.status, tt.message)

			if recorder.Code != tt.status {
				t.Errorf("RespondError() status = %d, want %d", recorder.Code, tt.status)
			}

			if diff := cmp.Diff(tt.want, decodeRestError(t, recorder)); diff != "" {
				t.Errorf("RespondError() body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRespondFailure(t *testing.T) {
	known := helpers.Failure{Cause: errKnown, Status: http.StatusConflict, Message: "already exists"}

	tests := []struct {
		name string
		err  error
		want helpers.RestError
	}{
		{
			name: "request_error",
			err:  fmt.Errorf("decode: %w", helpers.BadRequest("name is required")),
			want: helpers.RestError{Message: "name is required", Status: http.StatusBadRequest, Error: "invalid_request"},
		},
		{
			name: "known_failure",
			err:  fmt.Errorf("create: %w", errKnown),
			want: helpers.RestError{Message: "already exists", Status: http.StatusConflict, Error: "conflict"},
		},
		{
			name: "deadline_exceeded",
			err:  fmt.Errorf("query: %w", context.DeadlineExceeded),
			want: helpers.RestError{Message: "request timed out", Status: http.StatusGatewayTimeout, Error: "timeout"},
		},
		{
			name: "client_canceled",
			err:  fmt.Errorf("query: %w", context.Canceled),
			want: helpers.RestError{
				Message: "client closed request",
				Status:  helpers.StatusClientClosedRequest,
				Error:   "client_closed_request",
			},
		},
		{
			name: "unexpected_failure_hides_cause",
			err:  errors.New("dial tcp 10.0.0.5:5432: password authentication failed for user admin"),
			want: helpers.RestError{
				Message: "internal server error",
				Status:  http.StatusInternalServerError,
				Error:   "internal_error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

			helpers.RespondFailure(recorder, request, tt.err, known)

			if recorder.Code != tt.want.Status {
				t.Errorf("RespondFailure(%v) status = %d, want %d", tt.err, recorder.Code, tt.want.Status)
			}

			if strings.Contains(recorder.Body.String(), "10.0.0.5") {
				t.Errorf("RespondFailure(%v) body = %s, want no internal detail", tt.err, recorder.Body)
			}

			if diff := cmp.Diff(tt.want, decodeRestError(t, recorder)); diff != "" {
				t.Errorf("RespondFailure(%v) body mismatch (-want +got):\n%s", tt.err, diff)
			}
		})
	}
}

func decodeRestError(t *testing.T, recorder *httptest.ResponseRecorder) helpers.RestError {
	t.Helper()

	var body helpers.RestError

	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %s: %v", recorder.Body, err)
	}

	return body
}
