package helpers_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/helpers"
)

type payload struct {
	Name  string `json:"name"`
	Count *int   `json:"count"`
}

func TestDecodeJSON(t *testing.T) {
	zero := 0

	tests := []struct {
		name        string
		contentType string
		body        string
		limit       int64
		want        payload
		wantStatus  int
	}{
		{name: "valid", contentType: "application/json", body: `{"name":"mug"}`, want: payload{Name: "mug"}},
		{name: "charset_parameter", contentType: "application/json; charset=utf-8", body: `{"name":"mug"}`, want: payload{Name: "mug"}},
		{name: "explicit_zero_differs_from_missing", contentType: "application/json", body: `{"name":"mug","count":0}`, want: payload{Name: "mug", Count: &zero}},
		{name: "missing_content_type", body: `{"name":"mug"}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "form_content_type", contentType: "application/x-www-form-urlencoded", body: `{"name":"mug"}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "unknown_field", contentType: "application/json", body: `{"name":"mug","role":"admin"}`, wantStatus: http.StatusBadRequest},
		{name: "wrong_type", contentType: "application/json", body: `{"name":7}`, wantStatus: http.StatusBadRequest},
		{name: "malformed", contentType: "application/json", body: `{"name":`, wantStatus: http.StatusBadRequest},
		{name: "empty_body", contentType: "application/json", body: ``, wantStatus: http.StatusBadRequest},
		{name: "repeated_member", contentType: "application/json", body: `{"name":"mug","name":"cup"}`, wantStatus: http.StatusBadRequest},
		{name: "member_in_another_case", contentType: "application/json", body: `{"NAME":"mug"}`, wantStatus: http.StatusBadRequest},
		{name: "invalid_utf8", contentType: "application/json", body: "{\"name\":\"mu\xffg\"}", wantStatus: http.StatusBadRequest},
		{name: "trailing_value", contentType: "application/json", body: `{"name":"mug"}{"name":"cup"}`, wantStatus: http.StatusBadRequest},
		{name: "trailing_garbage", contentType: "application/json", body: `{"name":"mug"} x`, wantStatus: http.StatusBadRequest},
		{name: "too_large", contentType: "application/json", body: `{"name":"` + strings.Repeat("a", 64) + `"}`, limit: 16, wantStatus: http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", tt.contentType)

			if tt.limit > 0 {
				request.Body = http.MaxBytesReader(httptest.NewRecorder(), request.Body, tt.limit)
			}

			var got payload

			err := helpers.DecodeJSON(request, &got)

			if status := statusOf(err); status != tt.wantStatus {
				t.Fatalf("DecodeJSON(%q) status = %d (%v), want %d", tt.body, status, err, tt.wantStatus)
			}

			if tt.wantStatus != 0 {
				return
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("DecodeJSON(%q) mismatch (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}

func TestParseID(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		want       int64
		wantStatus int
	}{
		{name: "valid", raw: "7", want: 7},
		{name: "largest", raw: "9223372036854775807", want: 9223372036854775807},
		{name: "zero", raw: "0", wantStatus: http.StatusBadRequest},
		{name: "negative", raw: "-3", wantStatus: http.StatusBadRequest},
		{name: "text", raw: "seven", wantStatus: http.StatusBadRequest},
		{name: "empty", raw: "", wantStatus: http.StatusBadRequest},
		{name: "overflow", raw: "9223372036854775808", wantStatus: http.StatusBadRequest},
		{name: "injection", raw: "1 OR 1=1", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := helpers.ParseID("item ID", tt.raw)

			if status := statusOf(err); status != tt.wantStatus {
				t.Fatalf("ParseID(%q) status = %d (%v), want %d", tt.raw, status, err, tt.wantStatus)
			}

			if got != tt.want {
				t.Errorf("ParseID(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseLimit(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		want       int
		wantStatus int
	}{
		{name: "missing_uses_fallback", raw: "", want: 20},
		{name: "valid", raw: "50", want: 50},
		{name: "maximum", raw: "100", want: 100},
		{name: "zero", raw: "0", wantStatus: http.StatusBadRequest},
		{name: "above_maximum", raw: "101", wantStatus: http.StatusBadRequest},
		{name: "text", raw: "many", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := helpers.ParseLimit(tt.raw, 20, 100)

			if status := statusOf(err); status != tt.wantStatus {
				t.Fatalf("ParseLimit(%q) status = %d (%v), want %d", tt.raw, status, err, tt.wantStatus)
			}

			if got != tt.want {
				t.Errorf("ParseLimit(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestRequireText(t *testing.T) {
	tests := []struct {
		name       string
		value      string
		wantStatus int
	}{
		{name: "valid", value: "mug"},
		{name: "at_maximum", value: strings.Repeat("é", 10)},
		{name: "empty", value: "", wantStatus: http.StatusBadRequest},
		{name: "blank", value: " \t", wantStatus: http.StatusBadRequest},
		{name: "above_maximum", value: strings.Repeat("a", 11), wantStatus: http.StatusBadRequest},
		{name: "only_zero_width_characters", value: "\u200b\u2060", wantStatus: http.StatusBadRequest},
		{name: "direction_override", value: "a\u202eb", wantStatus: http.StatusBadRequest},
		{name: "joined_emoji", value: "\U0001F469\u200d\U0001F4BB"},
		{name: "null_character", value: "a\x00b", wantStatus: http.StatusBadRequest},
		{name: "line_break", value: "a\nb", wantStatus: http.StatusBadRequest},
		{name: "escape_sequence", value: "a\x1b[31mb", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := helpers.RequireText("name", tt.value, 10)

			if status := statusOf(err); status != tt.wantStatus {
				t.Errorf("RequireText(%q) status = %d (%v), want %d", tt.value, status, err, tt.wantStatus)
			}
		})
	}
}

func statusOf(err error) int {
	var rejected *helpers.RequestError
	if errors.As(err, &rejected) {
		return rejected.Status
	}

	if err != nil {
		return -1
	}

	return 0
}
