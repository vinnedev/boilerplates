package items_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/vinnedev/boilerplates/go/http/domain/entities"
	items_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/items"
	"github.com/vinnedev/boilerplates/go/http/tests/testdatabase"
	"github.com/vinnedev/boilerplates/go/http/tests/testserver"
)

const (
	timestamp     = "<timestamp>"
	hostileName   = `Robert'); DROP TABLE items;--`
	hostileItem   = `{"id":3,"name":"Robert'); DROP TABLE items;--","created_at":"` + timestamp + `"}`
	storedMug     = `{"id":1,"name":"mug","created_at":"` + timestamp + `"}`
	storedCup     = `{"id":2,"name":"cup","created_at":"` + timestamp + `"}`
	maxBodyBytes  = "512"
	oversizedName = 600
)

func TestItemContractsThroughRunningService(t *testing.T) {
	server := testserver.Start(t, testserver.Build(t), map[string]string{
		"DATABASE_URL":   testdatabase.Start(t),
		"MAX_BODY_BYTES": maxBodyBytes,
	})

	steps := []struct {
		name         string
		method       string
		path         string
		body         string
		wantStatus   int
		wantBody     string
		wantLocation string
	}{
		{
			name:       "v1_list_empty",
			method:     http.MethodGet,
			path:       "/api/v1/items",
			wantStatus: http.StatusOK,
			wantBody:   `{"items":[]}`,
		},
		{
			name:         "v1_create",
			method:       http.MethodPost,
			path:         "/api/v1/items",
			body:         `{"name":"mug"}`,
			wantStatus:   http.StatusCreated,
			wantBody:     storedMug,
			wantLocation: "/api/v1/items/1",
		},
		{
			name:         "v2_create",
			method:       http.MethodPost,
			path:         "/api/v2/items",
			body:         `{"name":"cup"}`,
			wantStatus:   http.StatusCreated,
			wantBody:     `{"data":` + storedCup + `}`,
			wantLocation: "/api/v2/items/2",
		},
		{
			name:         "hostile_name_is_stored_as_data",
			method:       http.MethodPost,
			path:         "/api/v1/items",
			body:         `{"name":"` + hostileName + `"}`,
			wantStatus:   http.StatusCreated,
			wantBody:     hostileItem,
			wantLocation: "/api/v1/items/3",
		},
		{
			name:       "repeated_create_conflicts",
			method:     http.MethodPost,
			path:       "/api/v2/items",
			body:       `{"name":"mug"}`,
			wantStatus: http.StatusConflict,
			wantBody:   `{"message":"item name already exists","status":409,"error":"conflict"}`,
		},
		{
			name:       "control_character_in_name",
			method:     http.MethodPost,
			path:       "/api/v1/items",
			body:       `{"name":"a\u0000b"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"name must not contain control characters","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "v1_get",
			method:     http.MethodGet,
			path:       "/api/v1/items/1",
			wantStatus: http.StatusOK,
			wantBody:   storedMug,
		},
		{
			name:       "v2_get",
			method:     http.MethodGet,
			path:       "/api/v2/items/1",
			wantStatus: http.StatusOK,
			wantBody:   `{"data":` + storedMug + `}`,
		},
		{
			name:       "v1_list_first_page",
			method:     http.MethodGet,
			path:       "/api/v1/items?limit=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"items":[` + storedMug + `,` + storedCup + `],"next_after":2}`,
		},
		{
			name:       "v2_list_last_page",
			method:     http.MethodGet,
			path:       "/api/v2/items?limit=2&after=2",
			wantStatus: http.StatusOK,
			wantBody:   `{"data":[` + hostileItem + `],"page":{"next_after":null}}`,
		},
		{
			name:       "v1_missing",
			method:     http.MethodGet,
			path:       "/api/v1/items/999",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"item not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "v2_missing",
			method:     http.MethodGet,
			path:       "/api/v2/items/999",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"item not found","status":404,"error":"not_found"}`,
		},
		{
			name:       "v1_invalid_id",
			method:     http.MethodGet,
			path:       "/api/v1/items/1%20OR%201=1",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"invalid item ID","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "v2_invalid_id",
			method:     http.MethodGet,
			path:       "/api/v2/items/abc",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"invalid item ID","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "unknown_field",
			method:     http.MethodPost,
			path:       "/api/v1/items",
			body:       `{"name":"jar","created_at":"2000-01-01T00:00:00Z"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"request body must be valid JSON with the documented fields","status":400,"error":"invalid_request"}`,
		},
		{
			name:       "body_above_limit",
			method:     http.MethodPost,
			path:       "/api/v2/items",
			body:       `{"name":"` + strings.Repeat("a", oversizedName) + `"}`,
			wantStatus: http.StatusRequestEntityTooLarge,
			wantBody:   `{"message":"request body is too large","status":413,"error":"payload_too_large"}`,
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
			path:       "/api/v2/items/1",
			wantStatus: http.StatusMethodNotAllowed,
			wantBody:   `{"message":"method not allowed","status":405,"error":"method_not_allowed"}`,
		},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			response := server.Request(t, step.method, step.path, step.body, http.Header{"Content-Type": {jsonType}})

			if response.Status != step.wantStatus {
				t.Errorf("%s %s status = %d, want %d", step.method, step.path, response.Status, step.wantStatus)
			}

			if got := response.Header.Get("Location"); got != step.wantLocation {
				t.Errorf("%s %s Location = %q, want %q", step.method, step.path, got, step.wantLocation)
			}

			got := maskTimestamps(decode(t, response.Body))
			if diff := cmp.Diff(decode(t, step.wantBody), got); diff != "" {
				t.Errorf("%s %s body mismatch (-want +got):\n%s", step.method, step.path, diff)
			}
		})
	}

	if strings.Contains(server.Logs(), hostileName) {
		t.Errorf("service logs contain a request body value, want bodies kept out of logs:\n%s", server.Logs())
	}
}

func TestItemRepository(t *testing.T) {
	pool := testdatabase.Connect(t, testdatabase.Start(t))
	repository := items_rep.NewRepository(pool, pool)
	ctx := t.Context()

	created, err := repository.Create(ctx, "mug")
	if err != nil {
		t.Fatalf("Create(mug) error = %v, want nil", err)
	}

	if created.ID != 1 || created.Name != "mug" || time.Since(created.CreatedAt) > time.Minute {
		t.Errorf("Create(mug) = %+v, want ID 1, name mug and a current timestamp", *created)
	}

	t.Run("duplicate_keeps_database_cause", func(t *testing.T) {
		_, err := repository.Create(ctx, "mug")

		var cause *pgconn.PgError
		if !errors.Is(err, items_rep.ErrNameTaken) || !errors.As(err, &cause) {
			t.Errorf("Create(mug) twice error = %v, want %v wrapping the database error", err, items_rep.ErrNameTaken)
		}
	})

	t.Run("constraint_rejects_blank_name", func(t *testing.T) {
		if _, err := repository.Create(ctx, ""); err == nil || errors.Is(err, items_rep.ErrNameTaken) {
			t.Errorf("Create(\"\") error = %v, want a check violation", err)
		}
	})

	t.Run("get_existing", func(t *testing.T) {
		got, err := repository.GetByID(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetByID(%d) error = %v, want nil", created.ID, err)
		}

		if diff := cmp.Diff(created, got); diff != "" {
			t.Errorf("GetByID(%d) mismatch (-want +got):\n%s", created.ID, diff)
		}
	})

	t.Run("get_missing_keeps_database_cause", func(t *testing.T) {
		_, err := repository.GetByID(ctx, 999)
		if !errors.Is(err, items_rep.ErrNotFound) || !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("GetByID(999) error = %v, want %v wrapping %v", err, items_rep.ErrNotFound, pgx.ErrNoRows)
		}
	})

	t.Run("list_is_ordered_and_bounded", func(t *testing.T) {
		for _, name := range []string{"cup", "pot"} {
			if _, err := repository.Create(ctx, name); err != nil {
				t.Fatalf("Create(%s) error = %v, want nil", name, err)
			}
		}

		got, err := repository.ListAfter(ctx, created.ID, 1)
		if err != nil {
			t.Fatalf("ListAfter(%d, 1) error = %v, want nil", created.ID, err)
		}

		if len(got) != 1 || got[0].Name != "cup" {
			t.Errorf("ListAfter(%d, 1) = %+v, want only cup", created.ID, names(got))
		}
	})

	t.Run("canceled_context_stops_the_query", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()

		if _, err := repository.GetByID(canceled, created.ID); !errors.Is(err, context.Canceled) {
			t.Errorf("GetByID() with a canceled context error = %v, want %v", err, context.Canceled)
		}
	})
}

func names(items []entities.Item) []string {
	collected := make([]string, 0, len(items))
	for _, item := range items {
		collected = append(collected, item.Name)
	}

	return collected
}

func maskTimestamps(value any) any {
	object, isObject := value.(map[string]any)
	if isObject {
		return maskObject(object)
	}

	list, isList := value.([]any)
	if !isList {
		return value
	}

	for index, element := range list {
		list[index] = maskTimestamps(element)
	}

	return list
}

func maskObject(object map[string]any) map[string]any {
	for key, value := range object {
		object[key] = maskTimestamps(value)
	}

	text, _ := object["created_at"].(string)
	if _, err := time.Parse(time.RFC3339Nano, text); err == nil {
		object["created_at"] = timestamp
	}

	return object
}
