package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func listWith(t *testing.T, token string) string {
	t.Helper()
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	c := NewProxyRouter(srv.URL).WithToken(token)
	if _, err := c.ListAccounts(context.Background()); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestProxyRouterSendsConfiguredToken(t *testing.T) {
	if got := listWith(t, " tok "); got != "Bearer tok" {
		t.Fatalf("Authorization = %q, want Bearer tok", got)
	}
}

func TestProxyRouterSendsNoAuthorizationWithoutToken(t *testing.T) {
	if got := listWith(t, ""); got != "" {
		t.Fatalf("Authorization = %q, want none", got)
	}
}
