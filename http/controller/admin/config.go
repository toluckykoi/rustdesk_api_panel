package admin

import (
	"context"
	"html"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"os"
	"strconv"
	"strings"
)

type Config struct {
}

type healthCheck struct {
	Key string `json:"key"`
	Ok  bool   `json:"ok"`
}

// Health 真实服务健康检查: API、数据库、hbbs(ID服务)、hbbr(中继服务)
func (co *Config) Health(c *gin.Context) {
	checks := make([]healthCheck, 4)
	// API 能响应本请求即视为正常
	checks[0] = healthCheck{Key: "api", Ok: true}

	// 数据库连通性
	if service.DB != nil {
		if sqlDB, err := service.DB.DB(); err == nil && sqlDB != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			checks[1] = healthCheck{Key: "database", Ok: sqlDB.PingContext(ctx) == nil}
			cancel()
		}
	}

	// hbbs/hbbr 控制台探活(发送 h 并校验有响应), 并发执行避免串行等待
	srvSvc := service.AllService.ServerService
	srv := srvSvc.CurServer(c)
	host := srvSvc.CmdHost(srv)
	idPort := srvSvc.EffectiveIdPort(srv)
	relayPort := srvSvc.EffectiveRelayPort(srv)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		out, err := service.AllService.ServerCmdService.SendCmdTo(host, idPort, "h", "")
		checks[2] = healthCheck{Key: "hbbs", Ok: err == nil && strings.TrimSpace(out) != ""}
	}()
	go func() {
		defer wg.Done()
		out, err := service.AllService.ServerCmdService.SendCmdTo(host, relayPort, "h", "")
		checks[3] = healthCheck{Key: "hbbr", Ok: err == nil && strings.TrimSpace(out) != ""}
	}()
	wg.Wait()

	okCount := 0
	for _, ck := range checks {
		if ck.Ok {
			okCount++
		}
	}
	percent := okCount * 100 / len(checks)
	status := "degraded"
	if okCount == len(checks) {
		status = "ok"
	}
	response.Success(c, gin.H{
		"status":  status,
		"percent": percent,
		"checks":  checks,
	})
}

// ServerConfig RUSTDESK服务配置
// @Tags ADMIN
// @Summary RUSTDESK服务配置
// @Description 服务配置,给webclient提供api-server
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/config/server [get]
// @Security token
func (co *Config) ServerConfig(c *gin.Context) {
	srvSvc := service.AllService.ServerService
	srv := srvSvc.CurServer(c)
	// 超级管理员可通过 server_id 查询参数指定查看某个服务端的配置
	if srvSvc.IsSuperAdmin(service.AllService.UserService.CurUser(c)) {
		if sid, err := strconv.ParseUint(c.Query("server_id"), 10, 64); err == nil && sid > 0 {
			if s := srvSvc.Info(uint(sid)); s.Id != 0 {
				srv = s
			}
		}
	}
	cf := &response.ServerConfigResponse{
		IdServer:    srv.IdServer,
		Key:         srvSvc.Key(srv),
		RelayServer: srv.RelayServer,
		ApiServer:   srv.ApiServer,
	}
	response.Success(c, cf)
}

// AppConfig APP服务配置
// @Tags ADMIN
// @Summary APP服务配置
// @Description APP服务配置
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/config/app [get]
// @Security token
func (co *Config) AppConfig(c *gin.Context) {
	response.Success(c, &gin.H{
		"web_client": global.Config.App.WebClient,
	})
}

// AdminConfig ADMIN服务配置
// @Tags ADMIN
// @Summary ADMIN服务配置
// @Description ADMIN服务配置
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/config/admin [get]
// @Security token
func (co *Config) AdminConfig(c *gin.Context) {

	u := &model.User{}
	token := c.GetHeader("api-token")
	if token != "" {
		u, _ = service.AllService.UserService.InfoByAccessToken(token)
		if !service.AllService.UserService.CheckUserEnable(u) {
			u.Id = 0
		}
	}

	if u.Id == 0 {
		response.Success(c, &gin.H{
			"title":   global.Config.Admin.Title,
			"version": service.AllService.AppService.GetAppVersion(),
		})
		return
	}

	hello := global.Config.Admin.Hello
	if hello == "" {
		helloFile := global.Config.Admin.HelloFile
		if helloFile != "" {
			b, err := os.ReadFile(helloFile)
			if err == nil && len(b) > 0 {
				hello = string(b)
			}
		}
	}

	//replace {{username}} to username
	hello = strings.Replace(hello, "{{username}}", html.EscapeString(u.Username), -1)
	response.Success(c, &gin.H{
		"title":   global.Config.Admin.Title,
		"hello":   hello,
		"version": service.AllService.AppService.GetAppVersion(),
	})
}
