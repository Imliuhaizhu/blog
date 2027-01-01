package chat

import "testing"

func TestDefaultAllowedOriginsUsesPublicBaseURL(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "http://120.79.138.168")
	origins := defaultSettings().AllowedOrigins
	if len(origins) != 1 || origins[0] != "http://120.79.138.168" {
		t.Fatalf("AllowedOrigins = %v, want 仅线上地址", origins)
	}

	t.Setenv("PUBLIC_BASE_URL", "")
	origins = defaultSettings().AllowedOrigins
	if len(origins) != 2 || origins[0] != "http://localhost:5173" || origins[1] != "http://127.0.0.1:5173" {
		t.Fatalf("AllowedOrigins = %v, want 本地开发地址列表", origins)
	}
}
