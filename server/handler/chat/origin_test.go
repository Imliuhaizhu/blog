package chat

import (
	"blog/dao"
	"blog/dao/model"
	"testing"
)

func TestSameHostOrigin(t *testing.T) {
	cases := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{name: "同主机同端口", host: "120.79.138.168", origin: "http://120.79.138.168", want: true},
		{name: "大小写不敏感", host: "Example.COM:8080", origin: "https://example.com:8080", want: true},
		{name: "端口不同", host: "120.79.138.168", origin: "http://120.79.138.168:8080", want: false},
		{name: "不同主机", host: "120.79.138.168", origin: "http://evil.example.com", want: false},
		{name: "空 Origin", host: "120.79.138.168", origin: "", want: false},
		{name: "非法 Origin", host: "120.79.138.168", origin: "://bad", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameHostOrigin(tc.host, tc.origin); got != tc.want {
				t.Fatalf("sameHostOrigin(%q, %q) = %v, want %v", tc.host, tc.origin, got, tc.want)
			}
		})
	}
}

func TestOriginAllowedReadsLatestSettings(t *testing.T) {
	service := NewService()

	var row model.Config
	if err := dao.Db.Where("name = ?", KeyAllowedOrigins).First(&row).Error; err != nil {
		t.Fatalf("读取默认配置失败: %v", err)
	}
	defer func() {
		_ = dao.Db.Model(&model.Config{}).Where("id = ?", row.ID).Update("value", row.Value).Error
		dao.InvalidateConfigCache()
	}()

	const prodOrigin = "http://120.79.138.168"
	if service.OriginAllowed(prodOrigin) {
		t.Fatalf("默认白名单不应放行 %s", prodOrigin)
	}
	if !service.OriginAllowed("") {
		t.Fatalf("无 Origin 的非浏览器客户端应放行")
	}

	if err := dao.Db.Model(&model.Config{}).
		Where("id = ?", row.ID).
		Update("value", row.Value+","+prodOrigin).Error; err != nil {
		t.Fatalf("更新白名单失败: %v", err)
	}
	dao.InvalidateConfigCache()

	if !service.OriginAllowed(prodOrigin) {
		t.Fatalf("修改配置后应实时生效，无需重启服务")
	}
}
