package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

type Peer struct {
}

// peerInScope 设备是否在当前管理员可见的服务端范围内
func peerInScope(c *gin.Context, p *model.Peer) bool {
	if p == nil || p.RowId == 0 {
		return false
	}
	sid, all := service.AllService.ServerService.Scope(c)
	if all {
		return true
	}
	if p.ServerId == sid {
		return true
	}
	// 兼容历史未回填服务端的数据: 按绑定用户归属判断
	return p.ServerId == 0 && p.UserId > 0 && service.AllService.ServerService.UserInScope(c, p.UserId)
}

// Detail 设备
// @Tags 设备
// @Summary 设备详情
// @Description 设备详情
// @Accept  json
// @Produce  json
// @Param id path int true "ID"
// @Success 200 {object} response.Response{data=model.Peer}
// @Failure 500 {object} response.Response
// @Router /admin/peer/detail/{id} [get]
// @Security token
func (ct *Peer) Detail(c *gin.Context) {
	id := c.Param("id")
	iid, _ := strconv.Atoi(id)
	u := service.AllService.PeerService.InfoByRowId(uint(iid))
	if peerInScope(c, u) {
		response.Success(c, u)
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
	return
}

// Create 创建设备
// @Tags 设备
// @Summary 创建设备
// @Description 创建设备
// @Accept  json
// @Produce  json
// @Param body body admin.PeerForm true "设备信息"
// @Success 200 {object} response.Response{data=model.Peer}
// @Failure 500 {object} response.Response
// @Router /admin/peer/create [post]
// @Security token
func (ct *Peer) Create(c *gin.Context) {
	f := &admin.PeerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	p := f.ToPeer()
	srvSvc := service.AllService.ServerService
	sid, all := srvSvc.Scope(c)
	if !all {
		p.ServerId = sid
	} else if p.ServerId > 0 {
		if srvSvc.Info(p.ServerId).Id == 0 {
			response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
			return
		}
	} else {
		p.ServerId = srvSvc.CurServer(c).Id
	}
	err := service.AllService.PeerService.Create(p)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// List 列表
// @Tags 设备
// @Summary 设备列表
// @Description 设备列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Param time_ago query int false "时间"
// @Param id query string false "ID"
// @Param hostname query string false "主机名"
// @Param uuids query string false "uuids 用逗号分隔"
// @Success 200 {object} response.Response{data=model.PeerList}
// @Failure 500 {object} response.Response
// @Router /admin/peer/list [get]
// @Security token
func (ct *Peer) List(c *gin.Context) {
	query := &admin.PeerQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	sid, all := service.AllService.ServerService.Scope(c)
	res := service.AllService.PeerService.List(query.Page, query.PageSize, func(tx *gorm.DB) {
		if !all {
			tx.Where("server_id = ?", sid)
		} else if query.ServerId > 0 {
			tx.Where("server_id = ?", query.ServerId)
		}
		if query.TimeAgo > 0 {
			lt := time.Now().Unix() - int64(query.TimeAgo)
			tx.Where("last_online_time < ?", lt)
		}
		if query.TimeAgo < 0 {
			lt := time.Now().Unix() + int64(query.TimeAgo)
			tx.Where("last_online_time > ?", lt)
		}
		if query.Id != "" {
			tx.Where("id like ?", "%"+utils.EscapeLike(query.Id)+"%")
		}
		if query.Hostname != "" {
			tx.Where("hostname like ?", "%"+utils.EscapeLike(query.Hostname)+"%")
		}
		if query.Uuids != "" {
			uuids := strings.Split(query.Uuids, ",")
			if len(uuids) > 1000 {
				uuids = uuids[:1000]
			}
			tx.Where("uuid in (?)", uuids)
		}
		if query.Username != "" {
			tx.Where("username like ?", "%"+utils.EscapeLike(query.Username)+"%")
		}
		if query.Ip != "" {
			tx.Where("last_online_ip like ?", "%"+utils.EscapeLike(query.Ip)+"%")
		}
		if query.Alias != "" {
			tx.Where("alias like ?", "%"+utils.EscapeLike(query.Alias)+"%")
		}
	})
	response.Success(c, res)
}

// Update 编辑
// @Tags 设备
// @Summary 设备编辑
// @Description 设备编辑
// @Accept  json
// @Produce  json
// @Param body body admin.PeerForm true "设备信息"
// @Success 200 {object} response.Response{data=model.Peer}
// @Failure 500 {object} response.Response
// @Router /admin/peer/update [post]
// @Security token
func (ct *Peer) Update(c *gin.Context) {
	f := &admin.PeerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.RowId == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	old := service.AllService.PeerService.InfoByRowId(f.RowId)
	if !peerInScope(c, old) {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	u := f.ToPeer()
	// 归属服务端不随编辑变更
	u.ServerId = old.ServerId
	err := service.AllService.PeerService.UpdateAdmin(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Delete 删除
// @Tags 设备
// @Summary 设备删除
// @Description 设备删除
// @Accept  json
// @Produce  json
// @Param body body admin.PeerForm true "设备信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/peer/delete [post]
// @Security token
func (ct *Peer) Delete(c *gin.Context) {
	f := &admin.PeerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	id := f.RowId
	errList := global.Validator.ValidVar(c, id, "required,gt=0")
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := service.AllService.PeerService.InfoByRowId(f.RowId)
	if peerInScope(c, u) {
		err := service.AllService.PeerService.Delete(u)
		if err == nil {
			response.Success(c, nil)
			return
		}
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
}

// BatchDelete 批量删除
// @Tags 设备
// @Summary 批量设备删除
// @Description 批量设备删除
// @Accept  json
// @Produce  json
// @Param body body admin.PeerBatchDeleteForm true "设备id"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/peer/batchDelete [post]
// @Security token
func (ct *Peer) BatchDelete(c *gin.Context) {
	f := &admin.PeerBatchDeleteForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if len(f.RowIds) == 0 || len(f.RowIds) > 10000 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	_, all := service.AllService.ServerService.Scope(c)
	allowed := f.RowIds
	if !all {
		// 仅删除本服务端范围内的设备(复用 peerInScope, 兼容历史 server_id=0 的数据)
		list := service.AllService.PeerService.List(1, 10000, func(tx *gorm.DB) {
			tx.Where("row_id in ?", f.RowIds)
		})
		allowed = make([]uint, 0, len(list.Peers))
		for _, p := range list.Peers {
			if peerInScope(c, p) {
				allowed = append(allowed, p.RowId)
			}
		}
		if len(allowed) == 0 {
			response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
			return
		}
	}
	err := service.AllService.PeerService.BatchDelete(allowed)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

func (ct *Peer) SimpleData(c *gin.Context) {
	f := &admin.SimpleDataQuery{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if len(f.Ids) == 0 || len(f.Ids) > 10000 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	for _, id := range f.Ids {
		if id == "" || len(id) > 64 {
			response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
			return
		}
	}
	sid, all := service.AllService.ServerService.Scope(c)
	res := service.AllService.PeerService.List(1, 99999, func(tx *gorm.DB) {
		//可以公开的情报
		tx.Select("id,version")
		tx.Where("id in (?)", f.Ids)
		if !all {
			tx.Where("server_id = ?", sid)
		}
	})
	response.Success(c, res)
}
