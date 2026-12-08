package lib_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/vinnedev/boilerplates/go/http/lib"
)

func TestRouter(t *testing.T) {
	router := newRouter()

	tests := []struct {
		name         string
		method       string
		path         string
		wantStatus   int
		wantBody     string
		wantAllow    string
		wantLocation string
	}{
		{name: "root_route", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantBody: "root"},
		{name: "group_route", method: http.MethodGet, path: "/api/v1/items/7", wantStatus: http.StatusOK, wantBody: "v1 item 7"},
		{name: "sibling_group_route", method: http.MethodGet, path: "/api/v2/items/7", wantStatus: http.StatusOK, wantBody: "v2 item 7"},
		{name: "head_follows_get", method: http.MethodHead, path: "/api/v1/items/7", wantStatus: http.StatusOK},
		{name: "group_policies_wrap_in_order", method: http.MethodGet, path: "/api/v1/admin/reports", wantStatus: http.StatusOK, wantBody: "outer inner reports"},
		{name: "route_only_in_one_group", method: http.MethodGet, path: "/api/v2/admin/reports", wantStatus: http.StatusNotFound, wantBody: "custom not found"},
		{name: "unknown_group", method: http.MethodGet, path: "/api/v3/items/7", wantStatus: http.StatusNotFound, wantBody: "custom not found"},
		{name: "unknown_path", method: http.MethodGet, path: "/api/v1/missing", wantStatus: http.StatusNotFound, wantBody: "custom not found"},
		{
			name:       "wrong_method",
			method:     http.MethodDelete,
			path:       "/api/v1/items/7",
			wantStatus: http.StatusMethodNotAllowed,
			wantBody:   "custom method not allowed",
			wantAllow:  "GET, HEAD",
		},
		{
			name:         "group_root_without_slash",
			method:       http.MethodGet,
			path:         "/api/v1",
			wantStatus:   http.StatusTemporaryRedirect,
			wantLocation: "/api/v1/",
		},
		{name: "group_root", method: http.MethodGet, path: "/api/v1/", wantStatus: http.StatusOK, wantBody: "v1 root"},
		{
			name:         "unclean_path",
			method:       http.MethodGet,
			path:         "/api/v1//items/../items/7",
			wantStatus:   http.StatusTemporaryRedirect,
			wantLocation: "/api/v1/items/7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil))

			if recorder.Code != tt.wantStatus {
				t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, recorder.Code, tt.wantStatus)
			}

			if tt.wantBody != "" && recorder.Body.String() != tt.wantBody {
				t.Errorf("%s %s body = %q, want %q", tt.method, tt.path, recorder.Body, tt.wantBody)
			}

			if got := recorder.Header().Get("Allow"); got != tt.wantAllow {
				t.Errorf("%s %s Allow = %q, want %q", tt.method, tt.path, got, tt.wantAllow)
			}

			if got := recorder.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("%s %s Location = %q, want %q", tt.method, tt.path, got, tt.wantLocation)
			}
		})
	}
}

func TestRouterRejectsRelativeRoutes(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		path   string
	}{
		{name: "group_prefix_without_slash", prefix: "api", path: "/items"},
		{name: "path_without_slash", prefix: "", path: "items"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered == nil {
					t.Errorf("Group(%q).HandleFunc(%q) did not panic, want a startup failure instead of a host pattern", tt.prefix, tt.path)
				}
			}()

			router := lib.NewRouter(text(http.StatusNotFound, "custom not found"), text(http.StatusMethodNotAllowed, "custom method not allowed"))
			router.Group(tt.prefix).HandleFunc(http.MethodGet, tt.path, text(http.StatusOK, "unreachable"))
		})
	}
}

func newRouter() *lib.Router {
	router := lib.NewRouter(text(http.StatusNotFound, "custom not found"), text(http.StatusMethodNotAllowed, "custom method not allowed"))
	router.HandleFunc(http.MethodGet, "/{$}", text(http.StatusOK, "root"))

	v1 := router.Group("/api/v1")
	v1.HandleFunc(http.MethodGet, "/{$}", text(http.StatusOK, "v1 root"))
	v1.HandleFunc(http.MethodGet, "/items/{id}", item("v1"))

	admin := v1.Group("/admin", prefix("outer "), prefix("inner "))
	admin.HandleFunc(http.MethodGet, "/reports", text(http.StatusOK, "reports"))

	v2 := router.Group("/api/v2")
	v2.HandleFunc(http.MethodGet, "/items/{id}", item("v2"))

	return router
}

func text(status int, body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	}
}

func item(version string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		id, _ := strconv.Atoi(request.PathValue("id"))
		_, _ = io.WriteString(writer, version+" item "+strconv.Itoa(id))
	}
}

func prefix(label string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			_, _ = io.WriteString(writer, label)

			next.ServeHTTP(writer, request)
		})
	}
}
