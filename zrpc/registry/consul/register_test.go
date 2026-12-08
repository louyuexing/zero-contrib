package consul

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/hashicorp/consul/api"
)

func TestNextReRegisterBackoff(t *testing.T) {
	tests := []struct {
		current time.Duration
		want    time.Duration
	}{
		{current: time.Second, want: 2 * time.Second},
		{current: 2 * time.Second, want: 4 * time.Second},
		{current: 16 * time.Second, want: 30 * time.Second},
		{current: 30 * time.Second, want: 30 * time.Second},
	}

	for _, tt := range tests {
		if got := nextReRegisterBackoff(tt.current); got != tt.want {
			t.Fatalf("nextReRegisterBackoff(%v) = %v, want %v", tt.current, got, tt.want)
		}
	}
}

func TestIsCheckMissing(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "404 status", err: api.StatusError{Code: http.StatusNotFound}, want: true},
		{name: "500 status", err: api.StatusError{Code: http.StatusInternalServerError}, want: false},
		{name: "unknown check id", err: errors.New(`Unexpected response code: 404 (Unknown check ID "x")`), want: true},
		{name: "check without ttl", err: errors.New(`CheckID "x" does not have associated TTL`), want: true},
		{name: "unknown service id", err: errors.New(`Unknown service ID "x"`), want: true},
		{name: "connection error", err: errors.New("connection refused"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isCheckMissing(tt.err); got != tt.want {
				t.Fatalf("isCheckMissing() = %v, want %v", got, tt.want)
			}
		})
	}
}
