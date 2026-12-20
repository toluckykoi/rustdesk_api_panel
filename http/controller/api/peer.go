package api

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	requstform "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"net/http"
)

type Peer struct {
}

// truncateRunes 按 rune 截断, 避免按字节截断破坏 UTF-8
func truncateRunes(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max])
}

// SysInfo
// @Tags System
// @Summary 提交系统信息
// @Description 提交系统信息
// @Accept  json
// @Produce  json
// @Param body body requstform.PeerForm true "系统信息表单"
// @Success 200 {string} string "SYSINFO_UPDATED,ID_NOT_FOUND"
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo [post]
func (p *Peer) SysInfo(c *gin.Context) {
	f := &requstform.PeerForm{}
	err := c.ShouldBindBodyWith(f, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == "" {
		c.String(http.StatusOK, "ID_NOT_FOUND")
		return
	}
	// 未认证入口: 限制设备 id/uuid 与元信息长度, 防止超长字段撑大数据库/索引
	if len(f.Id) > 64 || len(f.Uuid) > 128 {
		c.String(http.StatusOK, "ID_NOT_FOUND")
		return
	}
	f.Hostname = truncateRunes(f.Hostname, 255)
	f.Username = truncateRunes(f.Username, 255)
	f.Os = truncateRunes(f.Os, 64)
	f.Cpu = truncateRunes(f.Cpu, 255)
	f.Memory = truncateRunes(f.Memory, 64)
	f.Version = truncateRunes(f.Version, 64)
	// 未认证接口按服务端隔离: /s/:code/api/sysinfo 归属对应服务端, 默认路径归属默认服务端
	sid := service.AllService.ServerService.CurServer(c).Id
	// 未认证接口: 同一 uuid 不能被登记到两个不同设备 id 上, 否则可先占用他人设备 id
	if f.Uuid != "" {
		if ex := service.AllService.PeerService.FindByUuid(f.Uuid, sid); ex.RowId != 0 && ex.Id != f.Id {
			c.String(http.StatusOK, "ID_NOT_FOUND")
			return
		}
	}
	// 该设备 id 若有历史登录记录, 上报的 uuid 必须与最近一次登录一致,
	// 防止攻击者抢先以随机 uuid 占用他人设备 id, 导致真实设备上报被拒。
	llog := service.AllService.UserService.FindLatestLoginLogByDeviceId(f.Id, sid)
	if llog.Id != 0 && llog.Uuid != "" && llog.Uuid != f.Uuid {
		c.String(http.StatusOK, "ID_NOT_FOUND")
		return
	}
	fpe := f.ToPeer()
	pe := service.AllService.PeerService.FindById(f.Id, sid)
	if pe.RowId == 0 {
		pe = f.ToPeer()
		pe.ServerId = sid
		pe.UserId = service.AllService.UserService.FindLatestUserIdFromLoginLogByUuid(pe.Uuid, pe.Id, sid)
		err = service.AllService.PeerService.Create(pe)
		if err != nil {
			response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
			return
		}
	} else {
		// 未认证接口: 已存在且已登记 uuid 的设备必须携带一致 uuid。
		// 不能放行空 uuid, 否则攻击者只凭设备 id 就能篡改主机名/用户名等元数据。
		if pe.Uuid != "" && f.Uuid != pe.Uuid {
			c.String(http.StatusOK, "ID_NOT_FOUND")
			return
		}
		// 历史空 uuid 的设备只有在登录日志能证明 uuid 归属时才允许补写,
		// 否则攻击者可抢先占用设备 id 并写入任意 uuid。
		if pe.Uuid == "" && f.Uuid != "" && (llog.Id == 0 || llog.Uuid != f.Uuid || llog.DeviceId != f.Id) {
			c.String(http.StatusOK, "ID_NOT_FOUND")
			return
		}
		// 历史数据可能仍指向已删除用户, 先解除这种悬空关联。
		// struct Updates 会跳过零值, 必须显式置 0, 否则脏数据会一直保留。
		if pe.UserId != 0 && service.AllService.UserService.InfoById(pe.UserId).Id == 0 {
			if err = service.AllService.PeerService.ClearUserId(pe.RowId); err != nil {
				response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
				return
			}
			pe.UserId = 0
		}
		// 历史空 uuid 且本次由登录日志证明归属时, 用新 uuid 查绑定用户
		effectiveUuid := pe.Uuid
		if effectiveUuid == "" && f.Uuid != "" {
			effectiveUuid = f.Uuid
		}
		if pe.UserId == 0 {
			pe.UserId = service.AllService.UserService.FindLatestUserIdFromLoginLogByUuid(effectiveUuid, pe.Id, sid)
		}
		fpe.RowId = pe.RowId
		fpe.ServerId = pe.ServerId
		fpe.UserId = pe.UserId
		// 已有 uuid 的设备绝不允许通过未认证接口修改; 历史空 uuid 仅在
		// 登录日志证明归属时补写(上面的校验), 否则保持为空。
		fpe.Uuid = effectiveUuid
		err = service.AllService.PeerService.Update(fpe)
		if err != nil {
			response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
			return
		}
	}
	//SYSINFO_UPDATED 上传成功
	//ID_NOT_FOUND 下次心跳会上传
	//直接响应文本
	c.String(http.StatusOK, "SYSINFO_UPDATED")
}

// SysInfoVer
// @Tags System
// @Summary 获取系统版本信息
// @Description 获取系统版本信息
// @Accept  json
// @Produce  json
// @Success 200 {string} string ""
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo_ver [post]
func (p *Peer) SysInfoVer(c *gin.Context) {
	//读取resources/version文件
	v := service.AllService.AppService.GetAppVersion()
	// 加上启动时间，方便client上传信息
	v = fmt.Sprintf("%s\n%s", v, service.AllService.AppService.GetStartTime())
	c.String(http.StatusOK, v)
}
