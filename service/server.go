package service

import (
	"errors"
	"os"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

// ServerServer 管理多个 RustDesk 自建服务端(hbbs/hbbr)
type ServerService struct{}

var serverCodeRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)

// ctx key
const (
	CtxCurServerKey = "curServer"
	CtxExplicitSrv  = "explicitServer"
)

// List 服务端列表
func (ss *ServerService) List(page, pageSize uint, where func(*gorm.DB) *gorm.DB) (res *model.ServerList) {
	res = &model.ServerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Server{})
	if where != nil {
		tx = where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize)).Order("id asc").Find(&res.Servers)
	return
}

// Info 按ID查询
func (ss *ServerService) Info(id uint) *model.Server {
	s := &model.Server{}
	if id == 0 {
		return s
	}
	DB.Where("id = ?", id).First(s)
	return s
}

// InfoByCode 按 Code 查询
func (ss *ServerService) InfoByCode(code string) *model.Server {
	s := &model.Server{}
	if code == "" {
		return s
	}
	DB.Where("code = ?", code).First(s)
	return s
}

// FromConfig 用全局配置构造默认服务端(数据库尚无服务端时的兜底)
func (ss *ServerService) FromConfig() *model.Server {
	if Config == nil {
		return &model.Server{IdModel: model.IdModel{Id: 1}, Name: "Default", Code: model.ServerDefaultCode, Status: model.COMMON_STATUS_ENABLE}
	}
	return &model.Server{
		IdModel:                   model.IdModel{Id: 1},
		Name:                      "Default",
		Code:                      model.ServerDefaultCode,
		IdServer:                  Config.Rustdesk.IdServer,
		RelayServer:               Config.Rustdesk.RelayServer,
		ApiServer:                 Config.Rustdesk.ApiServer,
		Key:                       Config.Rustdesk.Key,
		KeyFile:                   Config.Rustdesk.KeyFile,
		Personal:                  Config.Rustdesk.Personal,
		WebclientMagicQueryonline: Config.Rustdesk.WebclientMagicQueryonline,
		WsHost:                    Config.Rustdesk.WsHost,
		Status:                    model.COMMON_STATUS_ENABLE,
	}
}

// DefaultServer 默认服务端(最早创建且启用的服务端)
func (ss *ServerService) DefaultServer() *model.Server {
	s := &model.Server{}
	DB.Where("status = ?", model.COMMON_STATUS_ENABLE).Order("id asc").First(s)
	if s.Id != 0 {
		return s
	}
	return ss.FromConfig()
}

// DefaultServerId 默认服务端ID
// 与 DefaultServer 保持同一口径: 优先取最早创建的启用服务端, 避免默认服务端被禁用时
// 数据归属回退到一条不可用的记录
func (ss *ServerService) DefaultServerId() uint {
	s := &model.Server{}
	DB.Where("status = ?", model.COMMON_STATUS_ENABLE).Order("id asc").First(s)
	if s.Id != 0 {
		return s.Id
	}
	// 没有启用的服务端时回退到最早创建的一条, 保证归属字段仍指向真实记录
	s = &model.Server{}
	DB.Order("id asc").First(s)
	if s.Id != 0 {
		return s.Id
	}
	return 1
}

// Key 获取服务端公钥, key 为空时尝试读取 key_file
func (ss *ServerService) Key(s *model.Server) string {
	if s == nil {
		return ""
	}
	if s.Key != "" {
		return s.Key
	}
	if s.KeyFile != "" {
		b, err := os.ReadFile(s.KeyFile)
		if err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// validate 校验服务端字段
func (ss *ServerService) validate(s *model.Server) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Code = strings.TrimSpace(s.Code)
	s.IdServer = strings.TrimSpace(s.IdServer)
	s.RelayServer = strings.TrimSpace(s.RelayServer)
	s.ApiServer = strings.TrimSpace(s.ApiServer)
	s.CmdHost = strings.TrimSpace(s.CmdHost)
	s.KeyFile = strings.TrimSpace(s.KeyFile)
	if s.Name == "" {
		return errors.New("ServerNameRequired")
	}
	if len([]rune(s.Name)) > 64 {
		return errors.New("ServerNameTooLong")
	}
	if s.Code == "" {
		return errors.New("ServerCodeRequired")
	}
	if !serverCodeRe.MatchString(s.Code) {
		return errors.New("ServerCodeInvalid")
	}
	if s.CmdIdPort < 0 || s.CmdIdPort > 65535 || s.CmdRelayPort < 0 || s.CmdRelayPort > 65535 {
		return errors.New("ServerPortInvalid")
	}
	if s.Status != model.COMMON_STATUS_ENABLE && s.Status != model.COMMON_STATUS_DISABLED {
		s.Status = model.COMMON_STATUS_ENABLE
	}
	if len([]rune(s.Remark)) > 512 {
		s.Remark = string([]rune(s.Remark)[:512])
	}
	return nil
}

// Create 新增服务端
func (ss *ServerService) Create(s *model.Server) error {
	if err := ss.validate(s); err != nil {
		return err
	}
	if ss.InfoByCode(s.Code).Id != 0 {
		return errors.New("ServerCodeExists")
	}
	s.Id = 0
	return DB.Create(s).Error
}

// Update 更新服务端
func (ss *ServerService) Update(s *model.Server) error {
	old := ss.Info(s.Id)
	if old.Id == 0 {
		return errors.New("ServerNotFound")
	}
	if err := ss.validate(s); err != nil {
		return err
	}
	if ex := ss.InfoByCode(s.Code); ex.Id != 0 && ex.Id != s.Id {
		return errors.New("ServerCodeExists")
	}
	if old.Code == model.ServerDefaultCode && s.Code != model.ServerDefaultCode {
		return errors.New("DefaultServerCodeImmutable")
	}
	return DB.Model(&model.Server{}).Where("id = ?", s.Id).Updates(map[string]interface{}{
		"name":                        s.Name,
		"code":                        s.Code,
		"id_server":                   s.IdServer,
		"relay_server":                s.RelayServer,
		"api_server":                  s.ApiServer,
		"key":                         s.Key,
		"key_file":                    s.KeyFile,
		"personal":                    s.Personal,
		"webclient_magic_queryonline": s.WebclientMagicQueryonline,
		"ws_host":                     s.WsHost,
		"cmd_host":                    s.CmdHost,
		"cmd_id_port":                 s.CmdIdPort,
		"cmd_relay_port":              s.CmdRelayPort,
		"remark":                      s.Remark,
		"status":                      s.Status,
	}).Error
}

// Delete 删除服务端
func (ss *ServerService) Delete(s *model.Server) error {
	old := ss.Info(s.Id)
	if old.Id == 0 {
		return errors.New("ServerNotFound")
	}
	if old.Code == model.ServerDefaultCode {
		return errors.New("DefaultServerCannotDelete")
	}
	var uc int64
	DB.Model(&model.User{}).Where("server_id = ?", old.Id).Count(&uc)
	if uc > 0 {
		return errors.New("ServerHasUsers")
	}
	var pc int64
	DB.Model(&model.Peer{}).Where("server_id = ?", old.Id).Count(&pc)
	if pc > 0 {
		return errors.New("ServerHasPeers")
	}
	// 设备与用户已清空, 该服务端的历史记录(审计/登录日志/分享/指令)一并删除,
	// 避免留下永远无法访问、也无法通过界面清理的孤儿数据
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.AuditConn{}).Error; err != nil {
			return err
		}
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.AuditFile{}).Error; err != nil {
			return err
		}
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.AuditAlarm{}).Error; err != nil {
			return err
		}
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.LoginLog{}).Error; err != nil {
			return err
		}
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.ShareRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("server_id = ?", old.Id).Delete(&model.ServerCmd{}).Error; err != nil {
			return err
		}
		return tx.Delete(old).Error
	})
}

// IsSuperAdmin 全局超级管理员: 管理员且未绑定任何服务端
func (ss *ServerService) IsSuperAdmin(u *model.User) bool {
	if u == nil || u.Id == 0 {
		return false
	}
	return AllService.UserService.IsAdmin(u) && u.ServerId == 0
}

// Scope 返回当前用户的可见服务端范围: all=true 表示超级管理员可查看全部
func (ss *ServerService) Scope(c *gin.Context) (serverId uint, all bool) {
	u := AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 {
		return 0, false
	}
	if ss.IsSuperAdmin(u) {
		return 0, true
	}
	sid := u.ServerId
	if sid == 0 {
		sid = ss.DefaultServerId()
	}
	return sid, false
}

// ScopeWhere 为查询附加服务端过滤; 超级管理员不限制
func (ss *ServerService) ScopeWhere(c *gin.Context, tx *gorm.DB, column string) *gorm.DB {
	sid, all := ss.Scope(c)
	if !all {
		return tx.Where(column+" = ?", sid)
	}
	return tx
}

// UserInScope 校验目标用户是否在当前管理员可见范围内
func (ss *ServerService) UserInScope(c *gin.Context, userId uint) bool {
	sid, all := ss.Scope(c)
	if all {
		return true
	}
	if userId == 0 {
		return false
	}
	u := AllService.UserService.InfoById(userId)
	if u == nil || u.Id == 0 {
		return false
	}
	return u.ServerId == sid || (u.ServerId == 0 && !AllService.UserService.IsAdmin(u) && sid == ss.DefaultServerId())
}

// UserServerEnabled 用户所属服务端是否可用(未绑定服务端的超级管理员不受限)
func (ss *ServerService) UserServerEnabled(u *model.User) bool {
	if u == nil || u.Id == 0 {
		return false
	}
	if u.ServerId == 0 {
		return true
	}
	s := ss.Info(u.ServerId)
	return s.Id != 0 && s.Status == model.COMMON_STATUS_ENABLE
}

// CurServer 当前请求命中的服务端(显式 /s/:code/ 优先, 其次用户所属, 最后默认)
func (ss *ServerService) CurServer(c *gin.Context) *model.Server {
	if v, ok := c.Get(CtxCurServerKey); ok {
		if s, ok2 := v.(*model.Server); ok2 && s != nil && s.Id != 0 {
			return s
		}
	}
	if u := AllService.UserService.CurUser(c); u != nil && u.Id != 0 && u.ServerId != 0 {
		if s := ss.Info(u.ServerId); s.Id != 0 {
			return s
		}
	}
	return ss.DefaultServer()
}

// ExplicitServer 当前请求是否通过 /s/:code/ 显式指定了服务端
func (ss *ServerService) ExplicitServer(c *gin.Context) (*model.Server, bool) {
	if v, ok := c.Get(CtxExplicitSrv); ok {
		if b, ok2 := v.(bool); ok2 && b {
			if sv, ok3 := c.Get(CtxCurServerKey); ok3 {
				if s, ok4 := sv.(*model.Server); ok4 && s != nil && s.Id != 0 {
					return s, true
				}
			}
		}
	}
	return nil, false
}

// ForUser 用户所属服务端
func (ss *ServerService) ForUser(u *model.User) *model.Server {
	if u != nil && u.ServerId != 0 {
		if s := ss.Info(u.ServerId); s.Id != 0 {
			return s
		}
	}
	return ss.DefaultServer()
}

// UserServerId 用户的有效服务端ID (全局管理员/未分配账号按默认服务端处理数据归属)
func (ss *ServerService) UserServerId(u *model.User) uint {
	if u != nil && u.ServerId != 0 {
		return u.ServerId
	}
	return ss.DefaultServerId()
}

// EffectiveIdPort hbbs 控制台端口
func (ss *ServerService) EffectiveIdPort(s *model.Server) int {
	if s != nil && s.CmdIdPort > 0 {
		return s.CmdIdPort
	}
	if Config != nil && Config.Admin.IdServerPort > 1 {
		return Config.Admin.IdServerPort - 1
	}
	return 21115
}

// EffectiveRelayPort hbbr 控制台端口
func (ss *ServerService) EffectiveRelayPort(s *model.Server) int {
	if s != nil && s.CmdRelayPort > 0 {
		return s.CmdRelayPort
	}
	if Config != nil && Config.Admin.RelayServerPort > 0 {
		return Config.Admin.RelayServerPort
	}
	return 21117
}

// CmdHost 控制台命令目标主机
func (ss *ServerService) CmdHost(s *model.Server) string {
	if s == nil {
		return ""
	}
	h := strings.TrimSpace(s.CmdHost)
	// 兼容 "host:port" 写法, 仅保留主机部分
	if strings.Count(h, ":") == 1 {
		h = strings.Split(h, ":")[0]
	}
	return h
}
