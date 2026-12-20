package admin

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

type Rustdesk struct {
}

type RustdeskCmd struct {
	Cmd    string `json:"cmd"`
	Option string `json:"option"`
	Target string `json:"target"`
	// ServerId 仅全局超管可用于指定目标服务端, 其余账号固定为其所属服务端
	ServerId uint `json:"server_id"`
}

// targetServer 解析控制台命令的目标服务端: 超管可按 server_id 指定(默认当前服务端), 其他管理员仅能用所属服务端
func (r *Rustdesk) targetServer(c *gin.Context, reqServerId uint) *model.Server {
	srvSvc := service.AllService.ServerService
	u := service.AllService.UserService.CurUser(c)
	if srvSvc.IsSuperAdmin(u) && reqServerId > 0 {
		if s := srvSvc.Info(reqServerId); s.Id != 0 {
			return s
		}
		return nil
	}
	return srvSvc.CurServer(c)
}

func (r *Rustdesk) CmdList(c *gin.Context) {
	q := &admin.ServerCmdQuery{}
	if err := c.ShouldBindQuery(q); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	srvSvc := service.AllService.ServerService
	sid, all := srvSvc.Scope(c)
	keyword := strings.TrimSpace(q.Keyword)
	target := strings.TrimSpace(q.Target)

	// 系统命令 + 自定义命令合并后分页返回
	allCmds := make([]*model.ServerCmd, 0, len(model.SysIdServerCmds)+len(model.SysRelayServerCmds))
	appendSystem := func(cmds []*model.ServerCmd) {
		for _, cmd := range cmds {
			if target != "" && cmd.Target != target {
				continue
			}
			if keyword != "" && !serverCmdMatch(cmd, keyword) {
				continue
			}
			allCmds = append(allCmds, cmd)
		}
	}
	appendSystem(model.SysIdServerCmds)
	appendSystem(model.SysRelayServerCmds)

	customRes := service.AllService.ServerCmdService.List(1, 10000, func(tx *gorm.DB) *gorm.DB {
		if all {
			// 全局超管: 可通过 server_id 过滤, 不传则查看全部服务端命令
			if q.ServerId > 0 {
				tx = tx.Where("server_id = ?", q.ServerId)
			}
		} else {
			tx = tx.Where("server_id = ?", sid)
		}
		if target != "" {
			tx = tx.Where("target = ?", target)
		}
		if keyword != "" {
			like := "%" + keyword + "%"
			tx = tx.Where("(cmd LIKE ? OR alias LIKE ? OR option LIKE ? OR explain LIKE ?)", like, like, like, like)
		}
		return tx.Order("id asc")
	})
	allCmds = append(allCmds, customRes.ServerCmds...)

	page := q.Page
	if page == 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize == 0 {
		pageSize = 15
	}
	if pageSize > 1000 {
		pageSize = 1000
	}
	total := uint(len(allCmds))
	start := (page - 1) * pageSize
	end := start + pageSize
	pageList := make([]*model.ServerCmd, 0)
	if start < total {
		if end > total {
			end = total
		}
		pageList = allCmds[start:end]
	}
	response.Success(c, &model.ServerCmdList{
		ServerCmds: pageList,
		Pagination: model.Pagination{
			Page:     int64(page),
			PageSize: int64(pageSize),
			Total:    int64(total),
		},
	})
}

// serverCmdMatch 系统命令关键字匹配
func serverCmdMatch(cmd *model.ServerCmd, keyword string) bool {
	kw := strings.ToLower(keyword)
	return strings.Contains(strings.ToLower(cmd.Cmd), kw) ||
		strings.Contains(strings.ToLower(cmd.Alias), kw) ||
		strings.Contains(strings.ToLower(cmd.Option), kw) ||
		strings.Contains(strings.ToLower(cmd.Explain), kw)
}

func (r *Rustdesk) CmdDelete(c *gin.Context) {
	f := &model.ServerCmd{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}

	ex := service.AllService.ServerCmdService.Info(f.Id)
	if ex.Id == 0 || !r.cmdInScope(c, ex) {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}

	err := service.AllService.ServerCmdService.Delete(ex)
	if err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	response.Success(c, nil)
}

// cmdInScope 命令是否属于当前管理员可管理的服务端
func (r *Rustdesk) cmdInScope(c *gin.Context, cmd *model.ServerCmd) bool {
	sid, all := service.AllService.ServerService.Scope(c)
	if all {
		return true
	}
	return cmd.ServerId == sid
}

func (r *Rustdesk) CmdCreate(c *gin.Context) {
	form := &admin.ServerCmdForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, form)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	f := form.ToServerCmd()
	if f.Cmd == "" || strings.ContainsAny(f.Cmd, " \t\r\n") {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+"cmd")
		return
	}
	sid, all := service.AllService.ServerService.Scope(c)
	if all {
		if f.ServerId == 0 {
			f.ServerId = service.AllService.ServerService.CurServer(c).Id
		} else if service.AllService.ServerService.Info(f.ServerId).Id == 0 {
			response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
			return
		}
	} else {
		f.ServerId = sid
	}
	f.Id = 0
	err := service.AllService.ServerCmdService.Create(f)
	if err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	response.Success(c, nil)
}

func (r *Rustdesk) CmdUpdate(c *gin.Context) {
	form := &admin.ServerCmdForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, form)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	ex := service.AllService.ServerCmdService.Info(form.Id)
	if ex.Id == 0 || !r.cmdInScope(c, ex) {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	f := form.ToServerCmd()
	if f.Cmd == "" || strings.ContainsAny(f.Cmd, " \t\r\n") {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+"cmd")
		return
	}
	// 命令归属服务端不可通过更新迁移到范围之外
	f.ServerId = ex.ServerId
	err := service.AllService.ServerCmdService.Update(f)
	if err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	response.Success(c, nil)
}

func (r *Rustdesk) SendCmd(c *gin.Context) {
	rc := &RustdeskCmd{}
	if err := c.ShouldBindJSON(rc); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	rc.Cmd = strings.TrimSpace(rc.Cmd)
	rc.Option = strings.TrimSpace(rc.Option)
	if rc.Cmd == "" || len(rc.Cmd) > 128 || len(rc.Option) > 1024 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if rc.Target == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if rc.Target != model.ServerCmdTargetIdServer && rc.Target != model.ServerCmdTargetRelayServer {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}

	srv := r.targetServer(c, rc.ServerId)
	if srv == nil || srv.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	srvSvc := service.AllService.ServerService
	port := 0
	switch rc.Target {
	case model.ServerCmdTargetIdServer:
		port = srvSvc.EffectiveIdPort(srv)
	case model.ServerCmdTargetRelayServer:
		port = srvSvc.EffectiveRelayPort(srv)
	}

	res, err := service.AllService.ServerCmdService.SendCmdTo(srvSvc.CmdHost(srv), port, rc.Cmd, rc.Option)
	if err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	response.Success(c, res)
}
