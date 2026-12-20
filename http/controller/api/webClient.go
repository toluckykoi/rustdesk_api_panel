package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"time"
)

type WebClient struct {
}

// ServerConfig 服务配置
// @Tags WEBCLIENT
// @Summary 服务配置
// @Description 服务配置,给webclient提供api-server
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /server-config [get]
// @Security token
func (i *WebClient) ServerConfig(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	srvSvc := service.AllService.ServerService
	srv := srvSvc.CurServer(c)

	peers := map[string]*api.WebClientPeerPayload{}
	abs := service.AllService.AddressBookService.ListByUserIdAndCollectionId(u.Id, 0, 1, 10000)
	for _, ab := range abs.AddressBooks {
		pp := &api.WebClientPeerPayload{}
		pp.FromAddressBook(ab)
		peers[ab.Id] = pp
	}
	response.Success(
		c,
		gin.H{
			"id_server": srv.IdServer,
			"key":       srvSvc.Key(srv),
			"peers":     peers,
		},
	)
}

// SharedPeer 分享的peer
// @Tags WEBCLIENT
// @Summary 分享的peer
// @Description 分享的peer
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /shared-peer [post]
func (i *WebClient) SharedPeer(c *gin.Context) {
	j := &gin.H{}
	if err := c.ShouldBindJSON(j); err != nil || j == nil {
		response.Fail(c, 101, "share_token is required")
		return
	}
	t, ok := (*j)["share_token"].(string)
	if !ok || t == "" || len(t) > 128 {
		response.Fail(c, 101, "share_token is required")
		return
	}
	sr := service.AllService.AddressBookService.SharedPeer(t)
	if sr == nil || sr.Id == 0 {
		response.Fail(c, 101, "share not found")
		return
	}
	if sr.Expire != 0 {
		//判断是否过期,created_at + expire > now
		ca := time.Time(sr.CreatedAt)
		if ca.Add(time.Second * time.Duration(sr.Expire)).Before(time.Now()) {
			response.Fail(c, 101, "share expired")
			return
		}
	}

	ab := service.AllService.AddressBookService.InfoByUserIdAndId(sr.UserId, sr.PeerId)
	if ab.RowId == 0 {
		response.Fail(c, 101, "peer not found")
		return
	}
	// 一次性分享: 首次成功读取后立即删除, 保证"仅可使用一次"的语义
	if sr.PasswordType == "once" {
		consumed, err := service.AllService.ShareRecordService.ConsumeOnce(sr.Id)
		if err != nil {
			global.Logger.Warn("consume once share record failed: " + err.Error())
			response.Fail(c, 101, "share not found")
			return
		}
		if !consumed {
			// 已被其它并发请求消费
			response.Fail(c, 101, "share not found")
			return
		}
	}
	pp := &api.WebClientPeerPayload{}
	pp.FromShareRecord(sr)
	pp.Info.Username = ab.Username
	pp.Info.Hostname = ab.Hostname
	srvSvc := service.AllService.ServerService
	if explicitSrv, explicit := srvSvc.ExplicitServer(c); explicit && sr.ServerId != 0 && sr.ServerId != explicitSrv.Id {
		response.Fail(c, 101, "share not found")
		return
	}
	srv := srvSvc.DefaultServer()
	if sr.ServerId != 0 {
		if s := srvSvc.Info(sr.ServerId); s.Id != 0 {
			srv = s
		}
	}
	response.Success(c, gin.H{
		"id_server": srv.IdServer,
		"key":       srvSvc.Key(srv),
		"peer":      pp,
	})
}

// ServerConfigV2 服务配置
// @Tags WEBCLIENT_V2
// @Summary 服务配置
// @Description 服务配置,给webclient提供api-server
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /server-config-v2 [get]
// @Security token
func (i *WebClient) ServerConfigV2(c *gin.Context) {
	srvSvc := service.AllService.ServerService
	srv := srvSvc.CurServer(c)
	response.Success(
		c,
		gin.H{
			"id_server": srv.IdServer,
			"key":       srvSvc.Key(srv),
		},
	)
}
