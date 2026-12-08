package consul

import (
	"testing"
	"time"
)

func TestConsulConfigTimeout(t *testing.T) {
	tests := []struct {
		name string
		tgt  target
		want time.Duration
	}{
		{
			name: "default with wait",
			tgt:  target{Addr: "127.0.0.1:8500", Wait: 20 * time.Second},
			want: 30 * time.Second,
		},
		{
			name: "default without wait",
			tgt:  target{Addr: "127.0.0.1:8500"},
			want: 30 * time.Second,
		},
		{
			name: "long wait",
			tgt:  target{Addr: "127.0.0.1:8500", Wait: 55 * time.Second},
			want: 65 * time.Second,
		},
		{
			name: "explicit timeout",
			tgt:  target{Addr: "127.0.0.1:8500", Timeout: 5 * time.Second},
			want: 5 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.tgt.consulConfig()
			if cfg.HttpClient == nil {
				t.Fatal("consulConfig() returned nil HttpClient")
			}
			if cfg.HttpClient.Timeout != tt.want {
				t.Fatalf("HttpClient.Timeout = %v, want %v", cfg.HttpClient.Timeout, tt.want)
			}
		})
	}
}
