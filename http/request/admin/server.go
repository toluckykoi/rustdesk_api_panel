package admin

import (
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

type ServerForm struct {
	Id                        uint             `json:"id"`
	Name                      string           `json:"name" validate:"required,lte=64"`
	Code                      string           `json:"code" validate:"required,lte=32"`
	IdServer                  string           `json:"id_server" validate:"omitempty,lte=255"`
	RelayServer               string           `json:"relay_server" validate:"omitempty,lte=255"`
	ApiServer                 string           `json:"api_server" validate:"omitempty,lte=255"`
	Key                       string           `json:"key" validate:"omitempty,lte=255"`
	KeyFile                   string           `json:"key_file" validate:"omitempty,lte=255"`
	Personal                  int              `json:"personal"`
	WebclientMagicQueryonline int              `json:"webclient_magic_queryonline"`
	WsHost                    string           `json:"ws_host" validate:"omitempty,lte=255"`
	CmdHost                   string           `json:"cmd_host" validate:"omitempty,lte=255"`
	CmdIdPort                 int              `json:"cmd_id_port"`
	CmdRelayPort              int              `json:"cmd_relay_port"`
	Remark                    string           `json:"remark" validate:"omitempty,lte=512"`
	Status                    model.StatusCode `json:"status" validate:"required,gte=1,lte=2"`
}

func (sf *ServerForm) FromServer(s *model.Server) *ServerForm {
	sf.Id = s.Id
	sf.Name = s.Name
	sf.Code = s.Code
	sf.IdServer = s.IdServer
	sf.RelayServer = s.RelayServer
	sf.ApiServer = s.ApiServer
	sf.Key = s.Key
	sf.KeyFile = s.KeyFile
	sf.Personal = s.Personal
	sf.WebclientMagicQueryonline = s.WebclientMagicQueryonline
	sf.WsHost = s.WsHost
	sf.CmdHost = s.CmdHost
	sf.CmdIdPort = s.CmdIdPort
	sf.CmdRelayPort = s.CmdRelayPort
	sf.Remark = s.Remark
	sf.Status = s.Status
	return sf
}

func (sf *ServerForm) ToServer() *model.Server {
	s := &model.Server{}
	s.Id = sf.Id
	s.Name = sf.Name
	s.Code = sf.Code
	s.IdServer = sf.IdServer
	s.RelayServer = sf.RelayServer
	s.ApiServer = sf.ApiServer
	s.Key = sf.Key
	s.KeyFile = sf.KeyFile
	s.Personal = sf.Personal
	s.WebclientMagicQueryonline = sf.WebclientMagicQueryonline
	s.WsHost = sf.WsHost
	s.CmdHost = sf.CmdHost
	s.CmdIdPort = sf.CmdIdPort
	s.CmdRelayPort = sf.CmdRelayPort
	s.Remark = sf.Remark
	s.Status = sf.Status
	return s
}

type ServerQuery struct {
	PageQuery
	Name   string `form:"name"`
	Code   string `form:"code"`
	Status int    `form:"status"`
}

// ServerCmdQuery 服务端命令列表查询
type ServerCmdQuery struct {
	PageQuery
	Keyword  string `form:"keyword"`
	Target   string `form:"target"`
	ServerId uint   `form:"server_id"`
}

// ServerCmdForm 服务端自定义命令表单
type ServerCmdForm struct {
	Id       uint   `json:"id"`
	ServerId uint   `json:"server_id"`
	Cmd      string `json:"cmd" validate:"required,lte=128" label:"cmd"`
	Alias    string `json:"alias" validate:"omitempty,lte=128" label:"alias"`
	Option   string `json:"option" validate:"omitempty,lte=255" label:"option"`
	Explain  string `json:"explain" validate:"omitempty,lte=255" label:"explain"`
	Target   string `json:"target" validate:"required,oneof=21115 21117" label:"target"`
}

func (f *ServerCmdForm) ToServerCmd() *model.ServerCmd {
	return &model.ServerCmd{
		IdModel:  model.IdModel{Id: f.Id},
		ServerId: f.ServerId,
		Cmd:      strings.TrimSpace(f.Cmd),
		Alias:    strings.TrimSpace(f.Alias),
		Option:   strings.TrimSpace(f.Option),
		Explain:  strings.TrimSpace(f.Explain),
		Target:   f.Target,
	}
}
