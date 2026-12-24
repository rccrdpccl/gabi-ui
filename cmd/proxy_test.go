package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGabiClientServerVersion(t *testing.T) {
	gabi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Response{
			Result: Results{
				{"current_setting"},
				{"16.2"},
			},
		})
	}))
	defer gabi.Close()

	client := NewGabiClient(gabi.URL)
	client.SetToken("token")
	if got := client.ServerVersion(); got != "16.2" {
		t.Fatalf("ServerVersion = %q, want 16.2", got)
	}
}

func TestGabiClientServerVersionMissing(t *testing.T) {
	gabi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Response{Result: Results{}})
	}))
	defer gabi.Close()

	client := NewGabiClient(gabi.URL)
	client.SetToken("token")
	if got := client.ServerVersion(); got != "" {
		t.Fatalf("ServerVersion = %q, want empty", got)
	}
}
