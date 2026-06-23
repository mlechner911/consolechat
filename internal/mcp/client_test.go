package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAuthRoundTripper verifies that authRoundTripper successfully injects
// the Bearer token into outgoing HTTP request headers.
func TestAuthRoundTripper(t *testing.T) {
	testToken := "68e94c5c791e7323ae6884955d81e4f53245c0c0e69b9612fb84787550fb4fa0"

	// Set up a mock test server that asserts the presence of the header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		expectedHeader := "Bearer " + testToken
		if authHeader != expectedHeader {
			t.Errorf("expected Authorization header %q, got %q", expectedHeader, authHeader)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Configure client with the custom round tripper
	client := &http.Client{
		Transport: &authRoundTripper{
			token: testToken,
			next:  http.DefaultTransport,
		},
	}

	// Make request to mock server
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200 OK, got %d", resp.StatusCode)
	}
}
