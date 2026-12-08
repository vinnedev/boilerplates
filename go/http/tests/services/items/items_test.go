package items_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/domain/entities"
	"github.com/vinnedev/boilerplates/go/http/domain/repositories"
	items_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/items"
	"github.com/vinnedev/boilerplates/go/http/helpers"
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/routes"
	"github.com/vinnedev/boilerplates/go/http/services/items"
)

const (
	jsonType  = "application/json"
	createdAt = "2026-12-07T18:00:00Z"
	mug       = `{"id":1,"name":"mug","created_at":"` + createdAt + `"}`
	cup       = `{"id":2,"name":"cup","created_at":"` + createdAt + `"}`
	pot       = `{"id":3,"name":"pot","created_at":"` + createdAt + `"}`
	jar       = `{"id":4,"name":"jar","created_at":"` + createdAt + `"}`
)

var errStorage = errors.New("dial tcp 10.0.0.5:5432: connection refused")

func TestItemRoutes(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		path         string
		contentType  string
		body         string
		failure      error
		wantStatus   int
		wantBody     string
		wantLocation string
		wantAllow    string
	}{
		{
			name:       "v1_get_existing",
			method:     http.MethodGet,
			path:       "/api/v1/items/1",
			wantStatus: http.StatusOK,
			wantBody:   mug,
		},
		{
			name:       "v2_get_existing",
			method:     http.MethodGet,
			path:       "/api/v2/items/1",
			wantStatus: http.StatusOK,
			wantBody:   `{"data":` + mug + `}`,
		},
		{
			name:       "v1_get_invalid_id",
			method:     http.MethodGet,
			path:       "/api/v1/items/first",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"invalid item ID","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "v2_get_invalid_id",
			method:     http.MethodGet,
			path:       "/api/v2/items/0",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"invalid item ID","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "v1_get_missing",
			method:     http.MethodGet,
			path:       "/api/v1/items/99",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"item not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "v2_get_missing",
			method:     http.MethodGet,
			path:       "/api/v2/items/99",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"item not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "v1_list_first_page",
			method:     http.MethodGet,
			path:       "/api/v1/items?limit=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"items":[` + mug + `,` + cup + `],"next_after":2}`,
		},
		{
			name:       "v1_list_last_page",
			method:     http.MethodGet,
			path:       "/api/v1/items?limit=2&after=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"items":[` + pot + `]}`,
		},
		{
			name:       "v1_list_past_the_end",
			method:     http.MethodGet,
			path:       "/api/v1/items?after=3",
			wantStatus: http.StatusOK,
			wantBody:   `{"items":[]}`,
		},
		{
			name:       "v2_list_first_page",
			method:     http.MethodGet,
			path:       "/api/v2/items?limit=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"data":[` + mug + `,` + cup + `],"page":{"next_after":2}}`,
		},
		{
			name:       "v2_list_last_page",
			method:     http.MethodGet,
			path:       "/api/v2/items?limit=2&after=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"data":[` + pot + `],"page":{"next_after":null}}`,
		},
		{
			name:       "list_limit_above_maximum",
			method:     http.MethodGet,
			path:       "/api/v1/items?limit=101",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"limit must be between 1 and 100","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "list_invalid_cursor",
			method:     http.MethodGet,
			path:       "/api/v2/items?after=-1",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"invalid after","status":400,"error":"invalid_request"}`,
		},
		{
			name:         "v1_create",
			method:       http.MethodPost,
			path:         "/api/v1/items",
			contentType:  jsonType,
			body:         `{"name":"  jar "}`,
			wantStatus:   http.StatusCreated,
			wantBody:     jar,
			wantLocation: "/api/v1/items/4",
		},
		{
			name:         "v2_create",
			method:       http.MethodPost,
			path:         "/api/v2/items",
			contentType:  jsonType,
			body:         `{"name":"jar"}`,
			wantStatus:   http.StatusCreated,
			wantBody:     `{"data":` + jar + `}`,
			wantLocation: "/api/v2/items/4",
		},
		{
			name:        "create_duplicate_name",
			method:      http.MethodPost,
			path:        "/api/v1/items",
			contentType: jsonType,
			body:        `{"name":"mug"}`,
			wantStatus:  http.StatusConflict,
			wantBody:    `{"message":"item name already exists","status":409,"error":"conflict"}`,
		},
		{
			name:        "create_blank_name",
			method:      http.MethodPost,
			path:        "/api/v1/items",
			contentType: jsonType,
			body:        `{"name":"   "}`,
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"message":"name is required","status":400,"error":"invalid_request"}`,
		},
		{
			name:        "create_name_too_long",
			method:      http.MethodPost,
			path:        "/api/v2/items",
			contentType: jsonType,
			body:        `{"name":"` + strings.Repeat("a", 121) + `"}`,
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"message":"name must have at most 120 characters","status":400,"error":"invalid_request"}`,
		},
		{
			name:        "create_unknown_field",
			method:      http.MethodPost,
			path:        "/api/v1/items",
			contentType: jsonType,
			body:        `{"name":"jar","id":900}`,
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"message":"request body must be valid JSON with the documented fields","status":400,"error":"invalid_request"}`,
		},
		{
			name:        "create_wrong_content_type",
			method:      http.MethodPost,
			path:        "/api/v1/items",
			contentType: "text/plain",
			body:        `{"name":"jar"}`,
			wantStatus:  http.StatusUnsupportedMediaType,
			wantBody:    `{"message":"content type must be application/json","status":415,"error":"unsupported_media_type"}`,
		},
		{
			name:       "v1_only_operation_under_v2",
			method:     http.MethodGet,
			path:       "/api/v2/health",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"route not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "unknown_version",
			method:     http.MethodGet,
			path:       "/api/v3/items/1",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"route not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "unsupported_method",
			method:     http.MethodDelete,
			path:       "/api/v1/items/1",
			wantStatus: http.StatusMethodNotAllowed,
			wantBody:   `{"message":"method not allowed","status":405,"error":"method_not_allowed"}`,
			wantAllow:  "GET, HEAD",
		},
		{
			name:       "storage_failure_hides_cause",
			method:     http.MethodGet,
			path:       "/api/v1/items/1",
			failure:    errStorage,
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"message":"internal server error","status":500,"error":"internal_error"}`,
		},
		{
			name:       "storage_deadline",
			method:     http.MethodGet,
			path:       "/api/v2/items",
			failure:    fmt.Errorf("select items: %w", context.DeadlineExceeded),
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"message":"request timed out","status":504,"error":"timeout"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newHandler(t, &fakeItems{stored: seed(), failure: tt.failure})

			request := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(tt.body))
			request.Header.Set("Content-Type", tt.contentType)

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, recorder.Code, tt.wantStatus)
			}

			if got := recorder.Header().Get("Content-Type"); got != jsonType {
				t.Errorf("%s %s content type = %q, want %q", tt.method, tt.path, got, jsonType)
			}

			if got := recorder.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("%s %s Location = %q, want %q", tt.method, tt.path, got, tt.wantLocation)
			}

			if got := recorder.Header().Get("Allow"); got != tt.wantAllow {
				t.Errorf("%s %s Allow = %q, want %q", tt.method, tt.path, got, tt.wantAllow)
			}

			if diff := cmp.Diff(decode(t, tt.wantBody), decode(t, recorder.Body.String())); diff != "" {
				t.Errorf("%s %s body mismatch (-want +got):\n%s", tt.method, tt.path, diff)
			}
		})
	}
}

func TestService(t *testing.T) {
	t.Run("without_repositories", func(t *testing.T) {
		if _, err := items.GetByID(t.Context(), 1); !errors.Is(err, lib.ErrDatabaseNotConnected) {
			t.Errorf("GetByID(1) error = %v, want %v", err, lib.ErrDatabaseNotConnected)
		}
	})

	t.Run("missing_item", func(t *testing.T) {
		newHandler(t, &fakeItems{stored: seed()})

		if _, err := items.GetByID(t.Context(), 99); !errors.Is(err, items.ErrNotFound) {
			t.Errorf("GetByID(99) error = %v, want %v", err, items.ErrNotFound)
		}
	})

	t.Run("duplicate_name", func(t *testing.T) {
		newHandler(t, &fakeItems{stored: seed()})

		_, err := items.Create(t.Context(), contracts.CreateItemRequest{Name: "mug"})
		if !errors.Is(err, items.ErrNameTaken) {
			t.Errorf("Create(mug) error = %v, want %v", err, items.ErrNameTaken)
		}
	})

	t.Run("page_boundary", func(t *testing.T) {
		newHandler(t, &fakeItems{stored: seed()})

		page, err := items.List(t.Context(), 0, 3)
		if err != nil {
			t.Fatalf("List(0, 3) error = %v, want nil", err)
		}

		if len(page.Items) != 3 || page.NextAfter != nil {
			t.Errorf("List(0, 3) = %d items, next %v, want 3 items and no next page", len(page.Items), page.NextAfter)
		}
	})

	t.Run("storage_failure_keeps_cause", func(t *testing.T) {
		newHandler(t, &fakeItems{failure: errStorage})

		if _, err := items.List(t.Context(), 0, 3); !errors.Is(err, errStorage) {
			t.Errorf("List(0, 3) error = %v, want %v", err, errStorage)
		}
	})
}

func newHandler(t *testing.T, fake *fakeItems) http.Handler {
	t.Helper()

	lib.UseRepositories(&repositories.Container{Items: fake})
	t.Cleanup(lib.CloseDatabase)

	router := lib.NewRouter(
		restError(http.StatusNotFound, "route not found"),
		restError(http.StatusMethodNotAllowed, "method not allowed"),
	)
	routes.SetupRoutes(router.Group("/api/v1"), router.Group("/api/v2"))

	return router
}

func restError(status int, message string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		helpers.RespondError(writer, request, status, message)
	}
}

func decode(t *testing.T, body string) any {
	t.Helper()

	var value any

	if err := json.Unmarshal([]byte(body), &value); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}

	return value
}

func seed() []entities.Item {
	moment, _ := time.Parse(time.RFC3339, createdAt)

	return []entities.Item{
		{ID: 1, Name: "mug", CreatedAt: moment},
		{ID: 2, Name: "cup", CreatedAt: moment},
		{ID: 3, Name: "pot", CreatedAt: moment},
	}
}

type fakeItems struct {
	stored  []entities.Item
	failure error
}

func (fake *fakeItems) Create(_ context.Context, name string) (*entities.Item, error) {
	if fake.failure != nil {
		return nil, fake.failure
	}

	for _, existing := range fake.stored {
		if existing.Name == name {
			return nil, items_rep.ErrNameTaken
		}
	}

	moment, _ := time.Parse(time.RFC3339, createdAt)
	item := entities.Item{ID: int64(len(fake.stored) + 1), Name: name, CreatedAt: moment}
	fake.stored = append(fake.stored, item)

	return &item, nil
}

func (fake *fakeItems) GetByID(_ context.Context, id int64) (*entities.Item, error) {
	if fake.failure != nil {
		return nil, fake.failure
	}

	for _, existing := range fake.stored {
		if existing.ID == id {
			return &existing, nil
		}
	}

	return nil, items_rep.ErrNotFound
}

func (fake *fakeItems) ListAfter(_ context.Context, after int64, limit int) ([]entities.Item, error) {
	if fake.failure != nil {
		return nil, fake.failure
	}

	page := make([]entities.Item, 0, limit)

	for _, existing := range fake.stored {
		if existing.ID > after && len(page) < limit {
			page = append(page, existing)
		}
	}

	return page, nil
}
