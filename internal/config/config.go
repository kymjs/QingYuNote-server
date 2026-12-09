package config

import (
	"log"
	"os"
	"strconv"
	"strings"
)

// Config 来自环境变量（部署时用 systemd/docker envfile 注入）。
type Config struct {
	ListenAddr string

	MySQLDSN string

	JWTSecret string

	WechatAppID     string
	WechatAppSecret string

	// 华为帐号 OAuth（authorization_code 换 token）；redirect_uri 须与 AGC 配置一致。
	HuaweiClientID     string
	HuaweiClientSecret string
	HuaweiRedirectURI  string

	// Apple Sign In：校验 identity_token 的 aud（App ID / Services ID）。
	AppleClientID string

	// iOS Universal Link（微信等）：apple-app-site-association 中 appID 前缀，10 位 Team ID。
	AppleAppSiteAssociationTeamID string

	// App Store 内购（轻羽云）：校验客户端上报的 signedTransaction（JWS）。
	AppleIAPBundleID        string
	AppleIAPProductMonthly  string
	AppleIAPProductHalfYear string
	AppleIAPProductYearly   string
	AppleAppStoreAppID      int64 // App Store Connect「App 信息」中的 Apple ID（数字）；Production 校验链需要。

	// 华为应用内支付（Harmony 客户端 IAP）：OAuth 凭据见 AGC「API 管理 / OAuth 2.0 客户端」；商品 ID 与客户端常量一致。
	HuaweiIAPClientID        string
	HuaweiIAPClientSecret    string
	HuaweiIAPOrderSiteURL    string // 未传 account_flag 或 flag=0 时使用的订单域根 URL，中国大陆应用常用 DRCN
	HuaweiIAPPackageName     string // 须与 Harmony bundleName 一致，用于校验 purchaseTokenData.packageName
	HuaweiIAPProductMonthly  string
	HuaweiIAPProductHalfYear string
	HuaweiIAPProductYearly   string

	QingyuWebDAVBaseURL  string
	QingyuWebDAVUsername string
	QingyuWebDAVPassword string

	// 用户头像：上传到 NAS WebDAV；对外 CDN URL 写入 users.avatar_url。
	AvatarWebDAVBaseURL  string
	AvatarWebDAVUsername string
	AvatarWebDAVPassword string
	AvatarPublicBaseURL  string
	// 应用市场版本变更后写入会员配置；复用 Avatar WebDAV 的账号密码。
	AppMarketWebDAVBaseURL string

	PublicBaseURL string

	// 支付宝 App 支付（轻羽云等）：证书模式；应用私钥仅能通过环境变量或密钥文件注入服务端，勿提交仓库。
	AlipayAppID                  string
	AlipayAppPrivateKey          string // PEM；与 AlipayAppPrivateKeyPath 二选一
	AlipayAppPrivateKeyPath      string
	AlipayAppCertPublicPath      string // 应用公钥证书 .crt（开放平台「接口加签方式」）
	AlipayPlatformCertPublicPath string // 支付宝公钥证书 alipayCertPublicKey_RSA2.crt
	AlipayRootCertPath           string // alipayRootCert.crt
	AlipayProduction             bool   // true=正式环境；false=沙箱（须与开放平台沙箱应用一致）
	// alipay.trade.page.pay 同步跳转 return_url（桌面浏览器支付完成后回跳；须 https 可访问页）。
	AlipayPagePayReturnURL string

	// 支付宝 PC 网站支付（电脑网站支付）：独立 APPID + 证书，与移动端 App 支付分离。
	AlipayPcAppID                  string
	AlipayPcAppPrivateKey          string // PEM；与 AlipayPcAppPrivateKeyPath 二选一
	AlipayPcAppPrivateKeyPath      string
	AlipayPcAppCertPublicPath      string // 应用公钥证书 .crt
	AlipayPcPlatformCertPublicPath string // 支付宝公钥证书 alipayCertPublicKey_RSA2.crt
	AlipayPcRootCertPath           string // alipayRootCert.crt

	// 阿里云号码认证（短信验证码）：修改密码等场景 SendSmsVerifyCode / CheckSmsVerifyCode。
	AliyunAccessKeyID     string
	AliyunAccessKeySecret string
	AliyunSMSRegion       string
	AliyunSMSSignName     string
	AliyunSMSTemplateCode string
	AliyunSMSSchemeName   string
	// AliyunSMSTemplateParam JSON，默认 {"code":"##code##","min":"5"}；须与控制台模板变量一致。
	AliyunSMSTemplateParam string

	// 管理后台（panel 前端调用）：登录凭据与兑换码签发密钥。
	AdminUsername           string
	AdminPassword           string
	RedemptionIssueSecret   string
	FeishuRedemptionWebhook string
	FeishuFeedbackWebhook   string

	// 用户反馈写入飞书多维表格（与 Webhook 并存；未配齐则跳过写表）。
	FeishuBitableAppID       string
	FeishuBitableAppSecret   string
	FeishuBitableAppToken    string
	FeishuBitableTableID     string
	FeishuBitableFieldMode   string // name | id，默认 name
	FeishuBitableFieldContent     string
	FeishuBitableFieldUserID      string
	FeishuBitableFieldPhone       string
	FeishuBitableFieldType        string // 可选
	FeishuBitableFieldSubmittedAt string // 可选，日期字段写毫秒时间戳

	// MiniMax Token Plan：客户端 AI 创建标签（GET /api/v1/me/ai-tag-config 下发，勿提交仓库）。
	MiniMaxTokenPlanKey    string
	MiniMaxModel           string
	MiniMaxBaseURL         string
	MiniMaxReasoningEffort string

	// 网页分享：对象存储 + 公网页域名 + 无头浏览器出图。
	ShareWebDAVBaseURL   string
	ShareWebDAVUsername  string
	ShareWebDAVPassword  string
	SharePublicBaseURL   string
	SharePageBaseURL     string // 如 https://note.kymjs.com/share
	ShareChromePath      string // 可选，空则自动探测 chrome/chromium
	ShareRenderEnabled   bool
}

func getenv(key, def string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	return v
}

// parseAlipayProduction 未设置 ALIPAY_PRODUCTION 时默认正式环境；显式 false/0 为沙箱。
func parseAlipayProduction() bool {
	raw := strings.TrimSpace(os.Getenv("ALIPAY_PRODUCTION"))
	if raw == "" {
		return true
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return true
	}
	return b
}

func Load() *Config {
	c := &Config{
		ListenAddr: getenv("LISTEN_ADDR", ":9443"),

		MySQLDSN: getenv("MYSQL_DSN", ""),

		JWTSecret: getenv("JWT_SECRET", ""),

		WechatAppID:     getenv("WECHAT_APP_ID", ""),
		WechatAppSecret: getenv("WECHAT_APP_SECRET", ""),

		HuaweiClientID:     getenv("HUAWEI_CLIENT_ID", ""),
		HuaweiClientSecret: getenv("HUAWEI_CLIENT_SECRET", ""),
		HuaweiRedirectURI:  getenv("HUAWEI_REDIRECT_URI", ""),

		AppleClientID: getenv("APPLE_CLIENT_ID", ""),

		AppleAppSiteAssociationTeamID: getenv("APPLE_APP_SITE_ASSOCIATION_TEAM_ID", ""),

		AppleIAPBundleID: getenv("APPLE_IAP_BUNDLE_ID", "com.kymjs.note"),
		// 须与 App Store Connect 中 IAP 商品 ID 一致（Flutter 构建时可覆盖默认值）。
		AppleIAPProductMonthly:  getenv("APPLE_IAP_PRODUCT_MONTHLY", "com.kymjs.note.qingyu.monthly"),
		AppleIAPProductHalfYear: getenv("APPLE_IAP_PRODUCT_HALF_YEAR", "com.kymjs.note.qingyu.half_year"),
		AppleIAPProductYearly:   getenv("APPLE_IAP_PRODUCT_YEARLY", "com.kymjs.note.qingyu.yearly"),

		// 轻羽 WebDAV 仅通过部署环境注入，仓库内不设默认值，避免公开仓库泄露凭据。
		QingyuWebDAVBaseURL:  getenv("QINGYU_WEBDAV_BASE_URL", ""),
		QingyuWebDAVUsername: getenv("QINGYU_WEBDAV_USERNAME", ""),
		QingyuWebDAVPassword: getenv("QINGYU_WEBDAV_PASSWORD", ""),

		AvatarWebDAVBaseURL:  getenv("AVATAR_WEBDAV_BASE_URL", "https://cdn.kymjs.com:5006/cdn/note-avatar"),
		AvatarWebDAVUsername: getenv("AVATAR_WEBDAV_USERNAME", ""),
		AvatarWebDAVPassword: getenv("AVATAR_WEBDAV_PASSWORD", ""),
		AvatarPublicBaseURL:  strings.TrimRight(getenv("AVATAR_PUBLIC_BASE_URL", "http://cdn.kymjs.com:8843/note-avatar"), "/"),
		AppMarketWebDAVBaseURL: strings.TrimRight(
			getenv("APP_MARKET_WEBDAV_BASE_URL", "https://cdn.kymjs.com:5006/cdn/note"), "/",
		),

		PublicBaseURL: strings.TrimRight(getenv("PUBLIC_BASE_URL", "https://noteapi.kymjs.com"), "/"),

		AlipayAppID:                  getenv("ALIPAY_APP_ID", ""),
		AlipayAppPrivateKey:          getenv("ALIPAY_APP_PRIVATE_KEY", ""),
		AlipayAppPrivateKeyPath:      getenv("ALIPAY_APP_PRIVATE_KEY_PATH", ""),
		AlipayAppCertPublicPath:      getenv("ALIPAY_APP_CERT_PUBLIC_PATH", ""),
		AlipayPlatformCertPublicPath: getenv("ALIPAY_PLATFORM_CERT_PUBLIC_PATH", ""),
		AlipayRootCertPath:           getenv("ALIPAY_ROOT_CERT_PATH", ""),
		AlipayProduction:             parseAlipayProduction(),
		AlipayPagePayReturnURL:       strings.TrimSpace(getenv("ALIPAY_PAGE_PAY_RETURN_URL", "https://note.kymjs.com/vip.html?paid=1")),

		AlipayPcAppID:                  getenv("ALIPAY_PC_APP_ID", ""),
		AlipayPcAppPrivateKey:          getenv("ALIPAY_PC_APP_PRIVATE_KEY", ""),
		AlipayPcAppPrivateKeyPath:      getenv("ALIPAY_PC_APP_PRIVATE_KEY_PATH", ""),
		AlipayPcAppCertPublicPath:      getenv("ALIPAY_PC_APP_CERT_PUBLIC_PATH", ""),
		AlipayPcPlatformCertPublicPath: getenv("ALIPAY_PC_PLATFORM_CERT_PUBLIC_PATH", ""),
		AlipayPcRootCertPath:           getenv("ALIPAY_PC_ROOT_CERT_PATH", ""),

		AliyunAccessKeyID:      getenv("ALIYUN_ACCESS_KEY_ID", ""),
		AliyunAccessKeySecret:  getenv("ALIYUN_ACCESS_KEY_SECRET", ""),
		AliyunSMSRegion:        getenv("ALIYUN_SMS_REGION", "cn-hangzhou"),
		AliyunSMSSignName:      getenv("ALIYUN_SMS_SIGN_NAME", ""),
		AliyunSMSTemplateCode:  getenv("ALIYUN_SMS_TEMPLATE_CODE", ""),
		AliyunSMSSchemeName:    getenv("ALIYUN_SMS_SCHEME_NAME", ""),
		AliyunSMSTemplateParam: getenv("ALIYUN_SMS_TEMPLATE_PARAM", `{"code":"##code##","min":"5"}`),

		AdminUsername:           getenv("ADMIN_USERNAME", ""),
		AdminPassword:           getenv("ADMIN_PASSWORD", ""),
		RedemptionIssueSecret:   getenv("REDEMPTION_ISSUE_SECRET", ""),
		FeishuRedemptionWebhook: getenv("FEISHU_REDEMPTION_WEBHOOK_URL", ""),
		FeishuFeedbackWebhook:   getenv("FEISHU_FEEDBACK_WEBHOOK_URL", ""),

		FeishuBitableAppID:            getenv("FEISHU_BITABLE_APP_ID", ""),
		FeishuBitableAppSecret:        getenv("FEISHU_BITABLE_APP_SECRET", ""),
		FeishuBitableAppToken:         getenv("FEISHU_BITABLE_APP_TOKEN", ""),
		FeishuBitableTableID:          getenv("FEISHU_BITABLE_TABLE_ID", ""),
		FeishuBitableFieldMode:        getenv("FEISHU_BITABLE_FIELD_MODE", "name"),
		FeishuBitableFieldContent:     getenv("FEISHU_BITABLE_FIELD_CONTENT", ""),
		FeishuBitableFieldUserID:      getenv("FEISHU_BITABLE_FIELD_USER_ID", ""),
		FeishuBitableFieldPhone:       getenv("FEISHU_BITABLE_FIELD_PHONE", ""),
		FeishuBitableFieldType:        getenv("FEISHU_BITABLE_FIELD_TYPE", ""),
		FeishuBitableFieldSubmittedAt: getenv("FEISHU_BITABLE_FIELD_SUBMITTED_AT", ""),

		MiniMaxTokenPlanKey:    getenv("MINIMAX_TOKEN_PLAN_KEY", ""),
		MiniMaxModel:           getenv("MINIMAX_MODEL", "MiniMax-M2.7"),
		MiniMaxBaseURL:         strings.TrimRight(getenv("MINIMAX_BASE_URL", defaultMiniMaxBaseURL), "/"),
		MiniMaxReasoningEffort: getenv("MINIMAX_REASONING_EFFORT", ""),

		ShareWebDAVBaseURL:  getenv("SHARE_WEBDAV_BASE_URL", "https://cdn.kymjs.com:5006/cdn/note-share"),
		ShareWebDAVUsername: getenv("SHARE_WEBDAV_USERNAME", ""),
		ShareWebDAVPassword: getenv("SHARE_WEBDAV_PASSWORD", ""),
		SharePublicBaseURL:  strings.TrimRight(getenv("SHARE_PUBLIC_BASE_URL", "http://cdn.kymjs.com:8843/note-share"), "/"),
		SharePageBaseURL:    strings.TrimRight(getenv("SHARE_PAGE_BASE_URL", "https://note.kymjs.com/share"), "/"),
		ShareChromePath:     getenv("SHARE_CHROME_PATH", ""),
		ShareRenderEnabled:  parseBoolDefaultTrue("SHARE_RENDER_ENABLED"),
	}

	// 未单独配置分享 WebDAV 账号时复用头像上传凭据。
	if strings.TrimSpace(c.ShareWebDAVUsername) == "" {
		c.ShareWebDAVUsername = c.AvatarWebDAVUsername
	}
	if c.ShareWebDAVPassword == "" {
		c.ShareWebDAVPassword = c.AvatarWebDAVPassword
	}

	if c.JWTSecret == "" {
		log.Printf("warning: JWT_SECRET empty — auth tokens will be insecure; set in production")
	}
	if !c.QingyuWebDAVConfigured() {
		log.Printf("warning: QINGYU_WEBDAV_BASE_URL / USERNAME / PASSWORD unset — light-cloud WebDAV endpoint returns 503 until set")
	}
	if !c.AvatarWebDAVConfigured() {
		log.Printf("warning: AVATAR_WEBDAV_USERNAME / PASSWORD unset — avatar upload returns 503 until set")
	}
	if !c.ShareWebDAVConfigured() {
		log.Printf("warning: SHARE_WEBDAV_* / avatar credentials unset — note web share upload returns 503 until set")
	}
	if !c.AdminConfigured() {
		log.Printf("warning: ADMIN_USERNAME / ADMIN_PASSWORD unset — admin panel login returns 503 until set")
	}
	// App Store 数字 App ID：用于 JWS 在 Production 环境的校验；沙盒可留 0。
	if raw := strings.TrimSpace(getenv("APPLE_APP_STORE_APP_ID", "")); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			c.AppleAppStoreAppID = id
		} else {
			log.Printf("warning: APPLE_APP_STORE_APP_ID invalid: %v", err)
		}
	}

	c.HuaweiIAPClientID = getenv("HUAWEI_IAP_CLIENT_ID", "")
	c.HuaweiIAPClientSecret = getenv("HUAWEI_IAP_CLIENT_SECRET", "")
	c.HuaweiIAPOrderSiteURL = getenv("HUAWEI_IAP_ORDER_SITE_URL", "https://orders-drcn.iap.cloud.huawei.com.cn")
	c.HuaweiIAPPackageName = getenv("HUAWEI_IAP_PACKAGE_NAME", "com.kymjs.note")
	// 与 App Store 商品 ID 对齐，便于一套商品命名在双端配置。
	c.HuaweiIAPProductMonthly = getenv("HUAWEI_IAP_PRODUCT_MONTHLY", "com.kymjs.note.qingyu.monthly")
	c.HuaweiIAPProductHalfYear = getenv("HUAWEI_IAP_PRODUCT_HALF_YEAR", "com.kymjs.note.qingyu.half_year")
	c.HuaweiIAPProductYearly = getenv("HUAWEI_IAP_PRODUCT_YEARLY", "com.kymjs.note.qingyu.yearly")

	return c
}

// QingyuWebDAVConfigured 为 true 时方可向下发 NAS 端点与账号（password 仅运行时存在于进程中）。
func (c *Config) QingyuWebDAVConfigured() bool {
	return strings.TrimSpace(c.QingyuWebDAVBaseURL) != "" &&
		strings.TrimSpace(c.QingyuWebDAVUsername) != "" &&
		strings.TrimSpace(c.QingyuWebDAVPassword) != ""
}

// AvatarWebDAVConfigured 为 true 时允许 POST /api/v1/me/avatar。
func (c *Config) AvatarWebDAVConfigured() bool {
	return strings.TrimSpace(c.AvatarWebDAVBaseURL) != "" &&
		strings.TrimSpace(c.AvatarWebDAVUsername) != "" &&
		strings.TrimSpace(c.AvatarWebDAVPassword) != ""
}

// ShareWebDAVConfigured 为 true 时允许网页分享附件/长图上传。
func (c *Config) ShareWebDAVConfigured() bool {
	return strings.TrimSpace(c.ShareWebDAVBaseURL) != "" &&
		strings.TrimSpace(c.ShareWebDAVUsername) != "" &&
		strings.TrimSpace(c.ShareWebDAVPassword) != "" &&
		strings.TrimSpace(c.SharePublicBaseURL) != ""
}

func parseBoolDefaultTrue(key string) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return true
	}
	switch strings.ToLower(raw) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

func (c *Config) AppMarketWebDAVConfigured() bool {
	return strings.TrimSpace(c.AppMarketWebDAVBaseURL) != "" &&
		strings.TrimSpace(c.AvatarWebDAVUsername) != "" &&
		strings.TrimSpace(c.AvatarWebDAVPassword) != ""
}

func (c *Config) HuaweiOAuthConfigured() bool {
	return strings.TrimSpace(c.HuaweiClientID) != "" &&
		strings.TrimSpace(c.HuaweiClientSecret) != ""
}

func (c *Config) AppleSignInConfigured() bool {
	return len(c.AppleClientIDs()) > 0
}

// AppleClientIDs 返回允许的 identity_token aud 列表（逗号分隔）。
// iOS 原生登录 aud 为 Xcode Bundle ID；网页 OAuth 常见为 Services ID。
func (c *Config) AppleClientIDs() []string {
	raw := strings.TrimSpace(c.AppleClientID)
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AppleIAPVerifyConfigured 为 true 时允许校验苹果内购 JWS（Bundle ID 与各档位商品 ID 已配置）。
func (c *Config) AppleIAPVerifyConfigured() bool {
	return strings.TrimSpace(c.AppleIAPBundleID) != "" &&
		strings.TrimSpace(c.AppleIAPProductMonthly) != "" &&
		strings.TrimSpace(c.AppleIAPProductHalfYear) != "" &&
		strings.TrimSpace(c.AppleIAPProductYearly) != ""
}

// HuaweiIAPVerifyConfigured 为 true 时允许 Harmony 内购 purchaseToken 核销。
func (c *Config) HuaweiIAPVerifyConfigured() bool {
	return strings.TrimSpace(c.HuaweiIAPClientID) != "" &&
		strings.TrimSpace(c.HuaweiIAPClientSecret) != "" &&
		strings.TrimSpace(c.HuaweiIAPProductMonthly) != "" &&
		strings.TrimSpace(c.HuaweiIAPProductHalfYear) != "" &&
		strings.TrimSpace(c.HuaweiIAPProductYearly) != ""
}

// PlanFromHuaweiProductID 将华为 IAP 商品 ID 映射为订单 plan_id。
func (c *Config) PlanFromHuaweiProductID(productID string) string {
	p := strings.TrimSpace(productID)
	if p == "" {
		return ""
	}
	switch p {
	case strings.TrimSpace(c.HuaweiIAPProductMonthly):
		return "monthly"
	case strings.TrimSpace(c.HuaweiIAPProductHalfYear):
		return "half_year"
	case strings.TrimSpace(c.HuaweiIAPProductYearly):
		return "yearly"
	default:
		return ""
	}
}

// PlanFromAppleProductID 将 App Store 商品 ID 映射为订单 plan_id；无法识别时返回空串。
func (c *Config) PlanFromAppleProductID(productID string) string {
	p := strings.TrimSpace(productID)
	if p == "" {
		return ""
	}
	switch p {
	case strings.TrimSpace(c.AppleIAPProductMonthly):
		return "monthly"
	case strings.TrimSpace(c.AppleIAPProductHalfYear):
		return "half_year"
	case strings.TrimSpace(c.AppleIAPProductYearly):
		return "yearly"
	default:
		return ""
	}
}

func ParsePlanMonths(plan string) int {
	switch plan {
	case "monthly":
		return 1
	case "half_year":
		return 7
	case "yearly":
		return 12
	case "lifetime":
		// 终身买断不按月计；校验请用 ValidPlan / PlanAmountFen。
		return 0
	default:
		return 0
	}
}

// ValidPlan 是否为可下单的会员套餐（含终身买断）。
func ValidPlan(plan string) bool {
	return PlanAmountFen(plan) > 0
}

func PlanAmountFen(plan string) int {
	switch plan {
	case "monthly":
		return 1000
	case "half_year":
		return 5000
	case "yearly":
		return 7300
	case "lifetime":
		return 19900
	default:
		return 0
	}
}

// IsLifetimePlan 支付宝等网关的终身买断套餐（非兑换码 lifetime_vip）。
func IsLifetimePlan(plan string) bool {
	return strings.TrimSpace(plan) == "lifetime"
}

// AlipayCoreConfigured 为 true 时表示已配置证书模式所需全部文件/密钥（不校验文件是否可读）。
func (c *Config) AlipayCoreConfigured() bool {
	if strings.TrimSpace(c.AlipayAppID) == "" {
		return false
	}
	hasPK := strings.TrimSpace(c.AlipayAppPrivateKey) != "" || strings.TrimSpace(c.AlipayAppPrivateKeyPath) != ""
	if !hasPK {
		return false
	}
	return strings.TrimSpace(c.AlipayAppCertPublicPath) != "" &&
		strings.TrimSpace(c.AlipayPlatformCertPublicPath) != "" &&
		strings.TrimSpace(c.AlipayRootCertPath) != ""
}

// AlipayAppPayConfigured 为 true 时可签发 orderStr（依赖 PUBLIC_BASE_URL 拼异步通知地址）。
func (c *Config) AlipayAppPayConfigured() bool {
	return c.AlipayCoreConfigured() && strings.TrimSpace(c.PublicBaseURL) != ""
}

// AlipayPcCoreConfigured 为 true 时表示已配置 PC 网站支付所需全部文件/密钥。
func (c *Config) AlipayPcCoreConfigured() bool {
	if strings.TrimSpace(c.AlipayPcAppID) == "" {
		return false
	}
	hasPK := strings.TrimSpace(c.AlipayPcAppPrivateKey) != "" || strings.TrimSpace(c.AlipayPcAppPrivateKeyPath) != ""
	if !hasPK {
		return false
	}
	return strings.TrimSpace(c.AlipayPcAppCertPublicPath) != "" &&
		strings.TrimSpace(c.AlipayPcPlatformCertPublicPath) != "" &&
		strings.TrimSpace(c.AlipayPcRootCertPath) != ""
}

// AlipayPcPayConfigured 为 true 时可签发 page-pay（依赖 PUBLIC_BASE_URL 拼异步通知地址）。
func (c *Config) AlipayPcPayConfigured() bool {
	return c.AlipayPcCoreConfigured() && strings.TrimSpace(c.PublicBaseURL) != ""
}

// AliyunSMSConfigured 为 true 时允许发送/核验短信验证码（修改密码短信流程）。
func (c *Config) AliyunSMSConfigured() bool {
	return strings.TrimSpace(c.AliyunAccessKeyID) != "" &&
		strings.TrimSpace(c.AliyunAccessKeySecret) != "" &&
		strings.TrimSpace(c.AliyunSMSSignName) != "" &&
		strings.TrimSpace(c.AliyunSMSTemplateCode) != ""
}

// AdminConfigured 为 true 时允许管理后台登录与受保护接口。
func (c *Config) AdminConfigured() bool {
	return strings.TrimSpace(c.AdminUsername) != "" &&
		strings.TrimSpace(c.AdminPassword) != ""
}

// RedemptionIssueConfigured 为 true 时允许通过管理后台签发兑换码。
func (c *Config) RedemptionIssueConfigured() bool {
	return strings.TrimSpace(c.RedemptionIssueSecret) != ""
}

// FeishuBitableConfigured 为 true 时允许用户反馈写入飞书多维表格。
func (c *Config) FeishuBitableConfigured() bool {
	return strings.TrimSpace(c.FeishuBitableAppID) != "" &&
		strings.TrimSpace(c.FeishuBitableAppSecret) != "" &&
		strings.TrimSpace(c.FeishuBitableAppToken) != "" &&
		strings.TrimSpace(c.FeishuBitableTableID) != "" &&
		strings.TrimSpace(c.FeishuBitableFieldContent) != "" &&
		strings.TrimSpace(c.FeishuBitableFieldUserID) != ""
}

const defaultMiniMaxBaseURL = "https://api.minimaxi.com/v1"

// MiniMaxConfigured 为 true 时允许向已登录用户下发 AI 标签配置。
func (c *Config) MiniMaxConfigured() bool {
	return strings.TrimSpace(c.MiniMaxTokenPlanKey) != "" &&
		strings.TrimSpace(c.MiniMaxModel) != ""
}

// MiniMaxReasoningEffortForModel 返回下发给客户端的 reasoning.effort。
// 显式配置 MINIMAX_REASONING_EFFORT 时优先；否则 MiniMax-M3 默认 none（关闭推理输出）。
func (c *Config) MiniMaxReasoningEffortForModel() string {
	if v := strings.TrimSpace(c.MiniMaxReasoningEffort); v != "" {
		return v
	}
	model := strings.ToLower(strings.TrimSpace(c.MiniMaxModel))
	if strings.Contains(model, "m3") {
		return "none"
	}
	return ""
}

func ParseOrderIDParam(v string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0
	}
	return id
}
