package items_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"example.com/microservice/contracts"
	"example.com/microservice/routes"

	"github.com/gorilla/mux"
)

func TestVersionedRoutesRejectInvalidItemID(t *testing.T) {
	router := newRouter()

	request := httptest.NewRequest(http.MethodGet, "/api/v1/items/invalid", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	assertErrorResponse(t, recorder, contracts.ErrorResponse{
		Message: "invalid item ID",
		Status:  http.StatusBadRequest,
		Error:   "invalid_request",
	})
}

func TestVersionedRouteIsolation(t *testing.T) {
	router := newRouter()

	for _, path := range []string{"/api/v2/health", "/api/v3/items/1"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("path %q status = %d, want %d", path, recorder.Code, http.StatusNotFound)
		}
	}
}

func TestVersionedItemsIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("RUN_DB_TESTS=1 is required")
	}

	router := newRouter()

	t.Run("v1 existing item", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/items/1", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
		}

		var response contracts.ItemResponse
		if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		expected := contracts.ItemResponse{ID: 1, Name: "example"}
		if response != expected {
			t.Fatalf("response = %#v, want %#v", response, expected)
		}
	})

	t.Run("v1 missing item", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/items/999999999", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
		}

		assertErrorResponse(t, recorder, contracts.ErrorResponse{
			Message: "item not found",
			Status:  http.StatusNotFound,
			Error:   "not_found",
		})
	})

	t.Run("v2 existing item", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v2/items/1", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
		}

		var response contracts.ItemV2Response
		if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		expected := contracts.ItemV2Response{Data: contracts.ItemResponse{ID: 1, Name: "example"}}
		if response != expected {
			t.Fatalf("response = %#v, want %#v", response, expected)
		}
	})

	t.Run("v1 health", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
		}

		var response contracts.HealthResponse
		if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		expected := contracts.HealthResponse{Status: "ok"}
		if response != expected {
			t.Fatalf("response = %#v, want %#v", response, expected)
		}
	})
}

func newRouter() *mux.Router {
	router := mux.NewRouter()
	v1 := router.PathPrefix("/api/v1").Subrouter()
	v2 := router.PathPrefix("/api/v2").Subrouter()
	routes.SetupRoutes(v1, v2)

	return router
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, expected contracts.ErrorResponse) {
	t.Helper()

	var response contracts.ErrorResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response != expected {
		t.Fatalf("response = %#v, want %#v", response, expected)
	}
}
