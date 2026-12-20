package router

import (
	"github.com/gin-gonic/gin"
	_ "github.com/lejianwen/rustdesk-api/v2/docs/api"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func ApiInit(g *gin.Engine) {

	//swagger
	if global.Config.App.ShowSwagger == 1 {
		g.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.InstanceName("api")))
	}
	// 加载 HTML 模板
	g.LoadHTMLGlob("resources/templates/*")

	// 默认 /api 与多服务端 /s/:code/api 注册同一套客户端接口
	// 客户端在配置 api-server 时使用 https://<panel>/s/<code>, 即可按服务端获取配置/登录/心跳
	for _, prefix := range []string{"/api", "/s/:code/api"} {
		frg := g.Group(prefix)
		frg.Use(middleware.ResolveServer())
		registerApiRoutes(frg)
	}
}

func registerApiRoutes(frg *gin.RouterGroup) {

	{
		i := &api.Index{}
		frg.GET("/", i.Index)
		frg.GET("/version", i.Version)

		//心跳为未认证协议接口(客户端周期上报), 按 IP 限流防止灌库
		frg.POST("/heartbeat", middleware.IPRateLimit(300), i.Heartbeat)
	}

	{
		l := &api.Login{}
		// 如果返回oidc则可以通过oidc登录
		frg.GET("/login-options", l.LoginOptions)
		// 登录会执行 bcrypt/LDAP, 未认证接口按 IP 限流降低口令爆破与 CPU 消耗
		frg.POST("/login", middleware.IPRateLimit(60), l.Login)

	}

	{
		o := &api.Oauth{}
		// [method:POST] [uri:/api/oidc/auth]
		// oauth 发起接口未认证, 按 IP 限流防止批量发起待确认登录(钓鱼/内存占用)
		oauthLimit := middleware.IPRateLimit(30)
		frg.POST("/oidc/auth", oauthLimit, o.OidcAuth)
		// [method:GET] [uri:/api/oidc/auth-query?code=abc&id=xxxxx&uuid=xxxxx]
		// 轮询兑换端点限流(桌面客户端轮询频率约 30/min, 120/min 足够正常使用)
		frg.GET("/oidc/auth-query", middleware.IPRateLimit(120), o.OidcAuthQuery)
		//api/oauth/callback
		// 回调会同步请求外部 IdP, 未认证接口按 IP 限流, 防止被当作出站请求放大器
		oauthCallbackLimit := middleware.IPRateLimit(60)
		frg.GET("/oauth/callback", oauthCallbackLimit, o.OauthCallback)
		frg.GET("/oauth/login", oauthCallbackLimit, o.OauthCallback)
		frg.GET("/oauth/msg", middleware.IPRateLimit(120), o.Message)

		frg.GET("/oidc/callback", oauthCallbackLimit, o.OauthCallback)
		frg.GET("/oidc/login", oauthCallbackLimit, o.OauthCallback)
		frg.GET("/oidc/msg", middleware.IPRateLimit(120), o.Message)
	}
	{
		pe := &api.Peer{}
		//提交系统信息(未认证协议接口, 按 IP 限流防止伪造设备档案灌库)
		sysinfoLimit := middleware.IPRateLimit(300)
		frg.POST("/sysinfo", sysinfoLimit, pe.SysInfo)
		frg.POST("/sysinfo_ver", sysinfoLimit, pe.SysInfoVer)
	}

	if global.Config.App.WebClient == 1 {
		WebClientRoutes(frg)
	}

	{
		// 协议性未认证写接口按 IP 限流, 防止伪造审计数据灌库(存储 DoS)
		auditLimit := middleware.IPRateLimit(300)
		au := &api.Audit{}
		//[method:POST] [uri:/api/audit/conn]
		frg.POST("/audit/conn", auditLimit, au.AuditConn)
		//[method:POST] [uri:/api/audit/file]
		frg.POST("/audit/file", auditLimit, au.AuditFile)
		//[method:POST] [uri:/api/audit/alarm] rustdesk 1.5.x 告警审计
		frg.POST("/audit/alarm", auditLimit, au.AuditAlarm)
	}

	frg.Use(middleware.RustAuth())
	{
		// 已认证的审计查询/备注更新同样限流, 防止遍历 peer_id/session_id 篡改审计数据
		auditLimit := middleware.IPRateLimit(120)
		au := &api.Audit{}
		//[method:GET] [uri:/api/audit/conn/active?id=xx&session_id=xx&conn_type=0] rustdesk 1.5.x
		frg.GET("/audit/conn/active", auditLimit, au.AuditConnActive)
		//[method:PUT] [uri:/api/audit] {guid, note} rustdesk 1.5.x 会话备注
		frg.PUT("/audit", auditLimit, au.AuditNote)
	}
	{
		u := &api.User{}
		frg.GET("/user/info", u.Info)
		frg.POST("/currentUser", u.Info)
	}
	{
		l := &api.Login{}
		frg.POST("/logout", l.Logout)
	}
	{
		gr := &api.Group{}
		frg.GET("/users", gr.Users)
		frg.GET("/peers", gr.Peers)
		// /api/device-group/accessible?current=1&pageSize=100
		frg.GET("/device-group/accessible", gr.Device)
	}

	{
		ab := &api.Ab{}
		//获取地址
		frg.GET("/ab", ab.Ab)
		//更新地址
		frg.POST("/ab", ab.UpAb)
	}

	PersonalRoutes(frg)
	// 上传目录不对外提供静态访问: /upload 路由未认证且与上传写入目录(resources/upload)错位, 存在目录遍历与越权读取风险, 已移除
}

func PersonalRoutes(frg *gin.RouterGroup) {
	{
		ab := &api.Ab{}
		frg.POST("/ab/personal", ab.Personal)
		//[method:POST] [uri:/api/ab/settings] Request
		frg.POST("/ab/settings", ab.Settings)
		// [method:POST] [uri:/api/ab/shared/profiles?current=1&pageSize=100]
		frg.POST("/ab/shared/profiles", ab.SharedProfiles)
		//[method:POST] [uri:/api/ab/peers?current=1&pageSize=100&ab=1]
		frg.POST("/ab/peers", ab.Peers)
		// [method:POST] [uri:/api/ab/tags/1]
		frg.POST("/ab/tags/:guid", ab.PTags)
		//[method:POST] api/ab/peer/add/1
		frg.POST("/ab/peer/add/:guid", ab.PeerAdd)
		//[method:DELETE] [uri:/api/ab/peer/1]
		frg.DELETE("/ab/peer/:guid", ab.PeerDel)
		//[method:PUT] [uri:/api/ab/peer/update/1]
		frg.PUT("/ab/peer/update/:guid", ab.PeerUpdate)
		//[method:POST] [uri:/api/ab/tag/add/1]
		frg.POST("/ab/tag/add/:guid", ab.TagAdd)
		//[method:PUT] [uri:/api/ab/tag/rename/1]
		frg.PUT("/ab/tag/rename/:guid", ab.TagRename)
		//[method:PUT] [uri:/api/ab/tag/update/1]
		frg.PUT("/ab/tag/update/:guid", ab.TagUpdate)
		//[method:DELETE] [uri:/api/ab/tag/1]
		frg.DELETE("/ab/tag/:guid", ab.TagDel)

	}

}

func WebClientRoutes(frg *gin.RouterGroup) {
	w := &api.WebClient{}
	{
		// 游客分享端点未认证, 按 IP 限流防止批量枚举/滥用
		frg.POST("/shared-peer", middleware.IPRateLimit(60), w.SharedPeer)
	}
	{
		frg.POST("/server-config", middleware.RustAuth(), w.ServerConfig)
		frg.POST("/server-config-v2", middleware.RustAuth(), w.ServerConfigV2)
	}

}
