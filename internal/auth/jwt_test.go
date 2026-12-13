package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerifyMiddlewareAuthorization(t *testing.T) {
	t.Setenv("JWT_KEY", "test-signing-key-with-at-least-32-characters")

	t.Run("rejects malformed authorization headers", func(t *testing.T) {
		for _, header := range []string{"", "token", "Basic abc", "Bearer", "Bearer one two"} {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header.Set("Authorization", header)
			called := false

			VerifyMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				called = true
			})).ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnauthorized || called {
				t.Errorf("header %q: status=%d, next-called=%v", header, recorder.Code, called)
			}
		}
	})

	t.Run("passes the authenticated user id", func(t *testing.T) {
		token, err := CreateAcessToken(42)
		if err != nil {
			t.Fatalf("create token: %v", err)
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/protected", nil)
		request.Header.Set("Authorization", "Bearer "+token)

		VerifyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := r.Context().Value("userid").(int)
			if !ok || id != 42 {
				t.Errorf("middleware user id = %v, want 42", r.Context().Value("userid"))
			}
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
		}
	})

	t.Run("rejects an invalid token", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/protected", nil)
		request.Header.Set("Authorization", "Bearer not-a-jwt")
		VerifyMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Error("protected handler should not be called")
		})).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
		}
	})

}
