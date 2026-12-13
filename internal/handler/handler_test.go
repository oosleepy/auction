package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		body       string
		wantStatus int
	}{
		{name: "valid object", method: http.MethodPost, body: `{"name":"camera"}`, wantStatus: http.StatusOK},
		{name: "wrong method", method: http.MethodGet, body: `{"name":"camera"}`, wantStatus: http.StatusMethodNotAllowed},
		{name: "malformed JSON", method: http.MethodPost, body: `{"name":`, wantStatus: http.StatusBadRequest},
		{name: "unknown field", method: http.MethodPost, body: `{"name":"camera","extra":true}`, wantStatus: http.StatusBadRequest},
		{name: "multiple objects", method: http.MethodPost, body: `{"name":"camera"}{"name":"lens"}`, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tt.method, "/", strings.NewReader(tt.body))
			var input struct {
				Name string `json:"name"`
			}

			ok := decodeJSON(recorder, request, &input)
			if tt.wantStatus == http.StatusOK && !ok {
				t.Fatalf("decodeJSON rejected valid input: %s", recorder.Body.String())
			}
			if tt.wantStatus != http.StatusOK && ok {
				t.Fatal("decodeJSON accepted invalid input")
			}
			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
		})
	}
}

func TestSetbidRejectsInvalidInputWithoutServices(t *testing.T) {
	tests := []struct {
		name string
		body any
	}{
		{name: "missing auction name", body: map[string]any{"bid": "10", "time": 30}},
		{name: "non-positive starting bid", body: map[string]any{"name": "camera", "bid": "0", "time": 30}},
		{name: "non-positive duration", body: map[string]any{"name": "camera", "bid": "10", "time": 0}},
		{name: "duration above one year", body: map[string]any{"name": "camera", "bid": "10", "time": 31536001}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(tt.body)
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/setbid", bytes.NewReader(body))
			request = request.WithContext(context.WithValue(request.Context(), "userid", 1))
			(&App{}).Setbid(recorder, request)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestBidRejectsInvalidInputWithoutServices(t *testing.T) {
	for _, body := range []string{`{"name":"","bid":"100"}`, `{"name":"camera","bid":"0"}`, `{"name":"camera","bid":"not-a-number"}`} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/bid", strings.NewReader(body))
		(&App{}).Bid(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want %d", body, recorder.Code, http.StatusBadRequest)
		}
	}
}
