package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
)

type Server struct {
}

// ServerVisible 当前账号是否可管理指定服务端: 全局超管可管理全部, 其余仅本服务端
func (ct *Server) visibleServerId(c *gin.Context) (uint, bool) {
	srvSvc := service.AllService.ServerService
	u := service.AllService.UserService.CurUser(c)
	if srvSvc.IsSuperAdmin(u) {
		return 0, true
	}
	return srvSvc.UserServerId(u), false
}

// Detail 服务端详情
func (ct *Server) Detail(c *gin.Context) {
	id := c.Param("id")
	iid, _ := strconv.Atoi(id)
	sid, all := ct.visibleServerId(c)
	if !all && uint(iid) != sid {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	s := service.AllService.ServerService.Info(uint(iid))
	if s.Id > 0 {
		s.Key = service.AllService.ServerService.Key(s)
		response.Success(c, s)
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
}

// Create 新增服务端(仅全局超管)
func (ct *Server) Create(c *gin.Context) {
	if _, all := ct.visibleServerId(c); !all {
		response.Fail(c, 403, response.TranslateMsg(c, "NoAccess"))
		return
	}
	f := &admin.ServerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	s := f.ToServer()
	s.Id = 0
	err := service.AllService.ServerService.Create(s)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, s)
}

// List 服务端列表
func (ct *Server) List(c *gin.Context) {
	query := &admin.ServerQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	sid, all := ct.visibleServerId(c)
	res := service.AllService.ServerService.List(query.Page, query.PageSize, func(tx *gorm.DB) *gorm.DB {
		if !all {
			tx = tx.Where("id = ?", sid)
		}
		if query.Name != "" {
			tx = tx.Where("name like ?", "%"+utils.EscapeLike(query.Name)+"%")
		}
		if query.Code != "" {
			tx = tx.Where("code like ?", "%"+utils.EscapeLike(query.Code)+"%")
		}
		if query.Status > 0 {
			tx = tx.Where("status = ?", query.Status)
		}
		return tx
	})
	keySvc := service.AllService.ServerService
	for _, s := range res.Servers {
		s.Key = keySvc.Key(s)
	}
	response.Success(c, res)
}

// Update 编辑服务端(仅全局超管)
func (ct *Server) Update(c *gin.Context) {
	if _, all := ct.visibleServerId(c); !all {
		response.Fail(c, 403, response.TranslateMsg(c, "NoAccess"))
		return
	}
	f := &admin.ServerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	s := f.ToServer()
	err := service.AllService.ServerService.Update(s)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Delete 删除服务端(仅全局超管)
func (ct *Server) Delete(c *gin.Context) {
	if _, all := ct.visibleServerId(c); !all {
		response.Fail(c, 403, response.TranslateMsg(c, "NoAccess"))
		return
	}
	f := &admin.ServerForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidVar(c, f.Id, "required,gt=0")
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	s := service.AllService.ServerService.Info(f.Id)
	if s.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	if err := service.AllService.ServerService.Delete(s); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}
