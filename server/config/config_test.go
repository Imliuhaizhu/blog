package config

import "testing"

func TestGetPublicBaseURL(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", " http://120.79.138.168/ ")
	if got := GetPublicBaseURL(); got != "http://120.79.138.168" {
		t.Fatalf("GetPublicBaseURL() = %q, want %q", got, "http://120.79.138.168")
	}
	t.Setenv("PUBLIC_BASE_URL", "")
	if got := GetPublicBaseURL(); got != "" {
		t.Fatalf("GetPublicBaseURL() = %q, want empty", got)
	}
}

func TestValidatePublicBaseURL(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "未配置允许", value: ""},
		{name: "http 地址", value: "http://120.79.138.168"},
		{name: "https 地址", value: "https://blog.example.com"},
		{name: "缺少协议", value: "120.79.138.168", wantErr: true},
		{name: "不支持的协议", value: "ftp://120.79.138.168", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PUBLIC_BASE_URL", tc.value)
			err := ValidatePublicBaseURL()
			if tc.wantErr && err == nil {
				t.Fatalf("ValidatePublicBaseURL(%q) = nil, want error", tc.value)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidatePublicBaseURL(%q) error = %v, want nil", tc.value, err)
			}
		})
	}
}
