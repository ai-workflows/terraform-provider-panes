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

// A run.app host (resolved to the local test server) so isCloudRun is true.
func cloudRunClient(t *testing.T, router *httptest.Server, md *httptest.Server) *ProxyRouterClient {
	t.Helper()
	c := NewProxyRouter(router.URL)
	c.BaseURL = "http://proxy-router-staging-abc.us-central1.run.app"
	c.HTTPClient = &http.Client{Transport: rewriteTo(router.URL)}
	c.MetadataURL = md.URL
	return c
}

type rewriteTo string

func (r rewriteTo) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := http.NewRequest(http.MethodGet, string(r)+req.URL.Path, nil)
	req.URL.Scheme, req.URL.Host = u.URL.Scheme, u.URL.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestProxyRouterCloudRunKeepsIdTokenInServerlessHeader(t *testing.T) {
	var auth, serverless string
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, serverless = r.Header.Get("Authorization"), r.Header.Get("X-Serverless-Authorization")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer router.Close()
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("google-id-token\n"))
	}))
	defer md.Close()

	c := cloudRunClient(t, router, md).WithToken("caller-token")
	if _, err := c.ListAccounts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer caller-token" || serverless != "Bearer google-id-token" {
		t.Fatalf("Authorization=%q X-Serverless-Authorization=%q", auth, serverless)
	}
}

func TestProxyRouterCloudRunWithoutTokenKeepsIdTokenInAuthorization(t *testing.T) {
	var auth, serverless string
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, serverless = r.Header.Get("Authorization"), r.Header.Get("X-Serverless-Authorization")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer router.Close()
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("google-id-token"))
	}))
	defer md.Close()

	if _, err := cloudRunClient(t, router, md).ListAccounts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer google-id-token" || serverless != "" {
		t.Fatalf("Authorization=%q X-Serverless-Authorization=%q", auth, serverless)
	}
}

func TestProxyRouterCloudRunMetadataFailureStillSendsCallerToken(t *testing.T) {
	var auth, serverless string
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, serverless = r.Header.Get("Authorization"), r.Header.Get("X-Serverless-Authorization")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer router.Close()
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer md.Close()

	c := cloudRunClient(t, router, md).WithToken("caller-token")
	if _, err := c.ListAccounts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer caller-token" || serverless != "" {
		t.Fatalf("Authorization=%q X-Serverless-Authorization=%q", auth, serverless)
	}
}
