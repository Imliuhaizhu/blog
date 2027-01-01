package config

import "testing"

func TestSiteDefaultsUsePublicBaseURL(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "http://120.79.138.168/")
	if got := Defaults().FrontendURL; got != "http://120.79.138.168" {
		t.Fatalf("Defaults().FrontendURL = %q, want 线上地址", got)
	}
	if got := defaultCORSAllowedOrigins(); got != "http://120.79.138.168" {
		t.Fatalf("defaultCORSAllowedOrigins() = %q, want 线上地址", got)
	}

	t.Setenv("PUBLIC_BASE_URL", "")
	if got := Defaults().FrontendURL; got != "http://localhost:5173" {
		t.Fatalf("Defaults().FrontendURL = %q, want 本地开发地址", got)
	}
	if got := defaultCORSAllowedOrigins(); got != "http://localhost:5173,http://127.0.0.1:5173" {
		t.Fatalf("defaultCORSAllowedOrigins() = %q, want 本地开发地址列表", got)
	}
}
