package helpers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/microservice/contracts"
	"example.com/microservice/helpers"
)

func TestRespondError(t *testing.T) {
	recorder := httptest.NewRecorder()

	helpers.RespondError(recorder, http.StatusBadRequest, "invalid input", "invalid_request")

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("content type = %q, want %q", contentType, "application/json")
	}

	var response contracts.ErrorResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	expected := contracts.ErrorResponse{
		Message: "invalid input",
		Status:  http.StatusBadRequest,
		Error:   "invalid_request",
	}

	if response != expected {
		t.Fatalf("response = %#v, want %#v", response, expected)
	}
}

func TestRespondJSONMarshallingFailure(t *testing.T) {
	recorder := httptest.NewRecorder()

	helpers.RespondJSON(recorder, http.StatusOK, make(chan int))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	var response contracts.ErrorResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	expected := contracts.ErrorResponse{
		Message: "internal server error",
		Status:  http.StatusInternalServerError,
		Error:   "internal_error",
	}

	if response != expected {
		t.Fatalf("response = %#v, want %#v", response, expected)
	}
}
