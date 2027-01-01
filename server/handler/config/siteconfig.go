// Package config 管理可在后台「配置管理」中维护的站点基础配置。
package config

import (
	appconfig "blog/config"
	"blog/dao"
	"blog/dao/model"
)

const (
	ConfigGroup           = "site"
	KeyTitle              = "site.title"
	KeySubtitle           = "site.subtitle"
	KeyReportMail         = "site.report_email"
	KeyFrontendURL        = "site.frontend_url"
	KeyArticleLicense     = "site.article_license"
	KeyArticleLicenseURL  = "site.article_license_url"
	SecurityConfigGroup   = ConfigGroup
	KeyCORSAllowedOrigins = "security.cors_allowed_origins"
)

// Config 是站点基础与文章版权展示相关的配置。
type Config struct {
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	ReportEmail       string `json:"report_email"`
	FrontendURL       string `json:"frontend_url"`
	ArticleLicense    string `json:"article_license"`
	ArticleLicenseURL string `json:"article_license_url"`
}

// defaultFrontendURL 返回站点前端地址默认值：部署时配置了 PUBLIC_BASE_URL 就用它，
// 否则回退本地 Vite 开发地址。
func defaultFrontendURL() string {
	if base := appconfig.GetPublicBaseURL(); base != "" {
		return base
	}
	return "http://localhost:5173"
}

// defaultCORSAllowedOrigins 返回跨域白名单默认值：配置了 PUBLIC_BASE_URL 时只放行线上地址，
// 否则放行本地开发地址。
func defaultCORSAllowedOrigins() string {
	if base := appconfig.GetPublicBaseURL(); base != "" {
		return base
	}
	return "http://localhost:5173,http://127.0.0.1:5173"
}

// Defaults 返回未配置时的默认站点配置。
func Defaults() Config {
	return Config{
		Title:             "我的博客",
		Subtitle:          "分享代码学习经验",
		ReportEmail:       "report@example.com",
		FrontendURL:       defaultFrontendURL(),
		ArticleLicense:    "CC BY-NC-SA 4.0",
		ArticleLicenseURL: "https://creativecommons.org/licenses/by-nc-sa/4.0/",
	}
}

// EnsureDefaults 确保 config 表存在站点与安全默认配置项，便于在后台直接修改。
func EnsureDefaults() error {
	defaults := Defaults()
	return dao.EnsureConfigDefaults([]model.Config{
		{Name: KeyTitle, Value: defaults.Title, GroupName: ConfigGroup},
		{Name: KeySubtitle, Value: defaults.Subtitle, GroupName: ConfigGroup},
		{Name: KeyReportMail, Value: defaults.ReportEmail, GroupName: ConfigGroup},
		{Name: KeyFrontendURL, Value: defaults.FrontendURL, GroupName: ConfigGroup},
		{Name: KeyArticleLicense, Value: defaults.ArticleLicense, GroupName: ConfigGroup},
		{Name: KeyArticleLicenseURL, Value: defaults.ArticleLicenseURL, GroupName: ConfigGroup},
		{Name: KeyCORSAllowedOrigins, Value: defaultCORSAllowedOrigins(), GroupName: SecurityConfigGroup},
	})
}

// Get 通过 dao/config 读取站点配置，缺失项回退到默认值。
func Get() Config {
	cfg := Defaults()
	cfg.Title = dao.ConfigString(KeyTitle, cfg.Title)
	cfg.Subtitle = dao.ConfigString(KeySubtitle, cfg.Subtitle)
	cfg.ReportEmail = dao.ConfigString(KeyReportMail, cfg.ReportEmail)
	cfg.FrontendURL = dao.ConfigString(KeyFrontendURL, cfg.FrontendURL)
	cfg.ArticleLicense = dao.ConfigString(KeyArticleLicense, cfg.ArticleLicense)
	cfg.ArticleLicenseURL = dao.ConfigString(KeyArticleLicenseURL, cfg.ArticleLicenseURL)
	return cfg
}
