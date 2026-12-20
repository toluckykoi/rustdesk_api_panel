package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	request "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type Audit struct {
}

// maxAuditNoteLen 备注/告警等自由文本字段的最大长度
const maxAuditNoteLen = 512

// maxAuditPeerIdLen 未认证审计接口中设备 id/会话标识等字段的最大长度
const maxAuditPeerIdLen = 128

func truncateField(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max])
}

// auditPeerExists 校验上报中的被控设备 id 是否真实存在。
// 审计上报接口为协议性未认证接口(rustdesk 客户端部分场景不带凭据),
// 这里以 peer 存在性校验阻断完全伪造的 peer_id 灌库/污染审计数据;
// 已存在的 peer_id 伪造记录仍依赖 IP 限流与后续审计人工核查。
func auditPeerExists(peerId string, serverId uint) bool {
	if peerId == "" {
		return false
	}
	return service.AllService.PeerService.FindById(peerId, serverId).RowId != 0
}

// truncateNote 按 rune 截断超长的备注文本
func truncateNote(note string) string {
	rs := []rune(note)
	if len(rs) <= maxAuditNoteLen {
		return note
	}
	return string(rs[:maxAuditNoteLen])
}

// AuditConn
// @Tags 审计
// @Summary 审计连接
// @Description 审计连接
// @Accept  json
// @Produce  json
// @Param body body request.AuditConnForm true "审计连接"
// @Success 200 {string} string ""
// @Failure 500 {object} response.Response
// @Router /audit/conn [post]
func (a *Audit) AuditConn(c *gin.Context) {
	af := &request.AuditConnForm{}
	err := c.ShouldBindBodyWith(af, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 备注为自由文本, 先截断再转换, 否则 ac 里仍是原始未截断内容
	af.Note = truncateNote(af.Note)
	// 未认证入口的其它字段也限制长度, 防止超长内容撑大数据库/索引
	af.Id = truncateField(af.Id, maxAuditPeerIdLen)
	af.Ip = truncateField(af.Ip, maxAuditPeerIdLen)
	af.Uuid = truncateField(af.Uuid, maxAuditPeerIdLen)
	af.Nonce = truncateField(af.Nonce, maxAuditPeerIdLen)
	af.ConnAuditRef = truncateField(af.ConnAuditRef, maxAuditPeerIdLen)
	for i := range af.Peer {
		af.Peer[i] = truncateField(af.Peer[i], maxAuditPeerIdLen)
	}
	ac := af.ToAuditConn()
	sid := service.AllService.ServerService.CurServer(c).Id
	ac.ServerId = sid
	// 防 M4: 未认证接口拒收不存在的 peer_id, 阻断伪造审计数据灌库
	if !auditPeerExists(af.Id, sid) {
		c.JSON(http.StatusForbidden, gin.H{"error": "peer not found"})
		return
	}
	if af.Action == model.AuditActionNew {
		service.AllService.AuditService.CreateAuditConn(ac)
	} else if af.Action == model.AuditActionClose {
		ex := service.AllService.AuditService.InfoByPeerIdAndConnId(af.Id, af.ConnId, sid)
		if ex.Id != 0 {
			ex.CloseTime = time.Now().Unix()
			service.AllService.AuditService.UpdateAuditConn(ex)
		}
	} else if af.Action == "" {
		// 1.5.x 控制端在会话中修改备注时只发送 {id, session_id, note},
		// 不携带 peer/conn_id 字段
		if af.Note != "" && !af.HasPeer() {
			service.AllService.AuditService.UpdateNoteByPeerIdAndSessionId(af.Id, ac.SessionId, af.Note, sid)
		} else if af.HasPeer() {
			ex := service.AllService.AuditService.InfoByPeerIdAndConnId(af.Id, af.ConnId, sid)
			if ex.Id != 0 {
				up := &model.AuditConn{
					IdModel:   model.IdModel{Id: ex.Id},
					FromPeer:  ac.FromPeer,
					FromName:  ac.FromName,
					SessionId: ac.SessionId,
					Type:      ac.Type,
				}
				service.AllService.AuditService.UpdateAuditConn(up)
			}
		}
	}
	response.Success(c, "")
}

// AuditConnActive
// @Tags 审计
// @Summary 查询活跃连接审计的 guid
// @Description rustdesk 1.5.x 控制端在会话中查询审计 guid, 响应体为 JSON 字符串 (model.dart _queryAuditGuid)
// @Produce  json
// @Param id query string true "被控端设备id"
// @Param session_id query string true "会话id"
// @Param conn_type query int false "连接类型"
// @Success 200 {string} string
// @Router /audit/conn/active [get]
func (a *Audit) AuditConnActive(c *gin.Context) {
	id := truncateField(c.Query("id"), maxAuditPeerIdLen)
	sessionId := truncateField(c.Query("session_id"), maxAuditPeerIdLen)
	if id == "" || sessionId == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}
	u := service.AllService.UserService.CurUser(c)
	sid := service.AllService.ServerService.CurServer(c).Id
	ex := service.AllService.AuditService.FindActiveByPeerIdAndSessionId(id, sessionId, sid)
	if ex.Id == 0 || ex.Guid == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}
	if !service.AllService.ServerService.IsSuperAdmin(u) && ex.ServerId != sid {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}
	// 只允许会话两端设备所属用户查询, 防止越权拿到他人会话 guid
	if !service.AllService.UserService.IsAdmin(u) {
		own := func(peerId string) bool {
			p := service.AllService.PeerService.FindById(peerId, sid)
			return p.RowId != 0 && p.UserId == u.Id
		}
		if !own(ex.PeerId) && !own(ex.FromPeer) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
			return
		}
	}
	// 客户端 jsonDecode(response.body) as String?, 需要返回带引号的 JSON 字符串
	c.JSON(http.StatusOK, ex.Guid)
}

// AuditNote
// @Tags 审计
// @Summary 按 guid 更新连接审计备注
// @Description rustdesk 1.5.x 会话结束补写备注 (dialog.dart PUT /api/audit)
// @Accept  json
// @Produce  json
// @Param body body request.AuditNoteForm true "备注"
// @Success 200 {string} string ""
// @Router /audit [put]
func (a *Audit) AuditNote(c *gin.Context) {
	af := &request.AuditNoteForm{}
	if err := c.ShouldBindJSON(af); err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if af.Guid == "" {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}
	af.Guid = truncateField(af.Guid, maxAuditPeerIdLen)
	af.Note = truncateNote(af.Note)
	// 备注只能由会话所属设备的用户(或管理员)修改
	ex := service.AllService.AuditService.InfoByGuid(af.Guid)
	if ex.Id == 0 {
		response.Error(c, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	u := service.AllService.UserService.CurUser(c)
	sid := service.AllService.ServerService.CurServer(c).Id
	if !service.AllService.ServerService.IsSuperAdmin(u) && ex.ServerId != sid {
		response.Error(c, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	if !service.AllService.UserService.IsAdmin(u) {
		own := func(peerId string) bool {
			p := service.AllService.PeerService.FindById(peerId, sid)
			return p.RowId != 0 && p.UserId == u.Id
		}
		// 会话备注可能由控制端填写, 允许会话任一端设备所属用户修改
		if !own(ex.PeerId) && !own(ex.FromPeer) {
			response.Error(c, response.TranslateMsg(c, "NoAccess"))
			return
		}
	}
	if err := service.AllService.AuditService.UpdateNoteByGuid(af.Guid, af.Note); err != nil {
		response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, "")
}

// AuditAlarm
// @Tags 审计
// @Summary 告警审计
// @Description rustdesk 1.5.x 告警上报 (connection.rs post_alarm_audit)
// @Accept  json
// @Produce  json
// @Param body body request.AuditAlarmForm true "告警"
// @Success 200 {string} string ""
// @Router /audit/alarm [post]
func (a *Audit) AuditAlarm(c *gin.Context) {
	af := &request.AuditAlarmForm{}
	err := c.ShouldBindBodyWith(af, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	af.Id = truncateField(af.Id, maxAuditPeerIdLen)
	af.Info = truncateNote(af.Info)
	af.Uuid = truncateField(af.Uuid, maxAuditPeerIdLen)
	af.Nonce = truncateField(af.Nonce, maxAuditPeerIdLen)
	af.ConnAuditRef = truncateField(af.ConnAuditRef, maxAuditPeerIdLen)
	// 防 M4: 未认证接口拒收不存在的 peer_id
	sid := service.AllService.ServerService.CurServer(c).Id
	if !auditPeerExists(af.Id, sid) {
		c.JSON(http.StatusForbidden, gin.H{"error": "peer not found"})
		return
	}
	alarm := af.ToAuditAlarm()
	alarm.ServerId = sid
	service.AllService.AuditService.CreateAuditAlarm(alarm)
	response.Success(c, "")
}

// AuditFile
// @Tags 审计
// @Summary 审计文件
// @Description 审计文件
// @Accept  json
// @Produce  json
// @Param body body request.AuditFileForm true "审计文件"
// @Success 200 {string} string ""
// @Failure 500 {object} response.Response
// @Router /audit/file [post]
func (a *Audit) AuditFile(c *gin.Context) {
	aff := &request.AuditFileForm{}
	err := c.ShouldBindBodyWith(aff, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	//ttt := &gin.H{}
	//c.ShouldBindBodyWith(ttt, binding.JSON)
	//fmt.Println(ttt)
	aff.Id = truncateField(aff.Id, maxAuditPeerIdLen)
	aff.PeerId = truncateField(aff.PeerId, maxAuditPeerIdLen)
	aff.Uuid = truncateField(aff.Uuid, maxAuditPeerIdLen)
	aff.Nonce = truncateField(aff.Nonce, maxAuditPeerIdLen)
	// 防 M4: 未认证接口拒收不存在的 peer_id
	sid := service.AllService.ServerService.CurServer(c).Id
	if !auditPeerExists(aff.Id, sid) {
		c.JSON(http.StatusForbidden, gin.H{"error": "peer not found"})
		return
	}
	// 控制自由文本长度, 避免未认证请求写入超长内容
	aff.Info = truncateNote(aff.Info)
	aff.Path = truncateNote(aff.Path)
	af := aff.ToAuditFile()
	af.ServerId = sid
	service.AllService.AuditService.CreateAuditFile(af)
	response.Success(c, "")
}
