package model

// Server RustDesk 自建服务端(hbbs/hbbr) 配置
type Server struct {
	IdModel
	Name string `json:"name" gorm:"default:'';not null"`
	// Code 服务端标识, 用于客户端访问路径 /s/<code>/api/..., 仅允许字母数字下划线中划线
	Code string `json:"code" gorm:"default:'';not null;uniqueIndex"`
	// RustDesk 公共配置
	IdServer    string `json:"id_server" gorm:"default:'';not null"`
	RelayServer string `json:"relay_server" gorm:"default:'';not null"`
	ApiServer   string `json:"api_server" gorm:"default:'';not null"`
	Key         string `json:"key" gorm:"default:'';not null"`
	KeyFile     string `json:"key_file" gorm:"default:'';not null"`
	// Personal / WebclientMagicQueryonline / WsHost 服务端级 WebClient 配置
	Personal                  int    `json:"personal" gorm:"default:0;not null"`
	WebclientMagicQueryonline int    `json:"webclient_magic_queryonline" gorm:"default:0;not null"`
	WsHost                    string `json:"ws_host" gorm:"default:'';not null"`
	// CmdHost 控制台命令目标主机(hbbs/hbbr 所在主机), 为空则连接本机
	CmdHost string `json:"cmd_host" gorm:"default:'';not null"`
	// CmdIdPort hbbs 控制台端口, 0 表示使用全局配置 admin.id-server-port-1
	CmdIdPort int `json:"cmd_id_port" gorm:"default:0;not null"`
	// CmdRelayPort hbbr 控制台端口, 0 表示使用全局配置 admin.relay-server-port
	CmdRelayPort int        `json:"cmd_relay_port" gorm:"default:0;not null"`
	Remark       string     `json:"remark" gorm:"default:'';not null"`
	Status       StatusCode `json:"status" gorm:"default:1;not null"`
	TimeModel
}

type ServerList struct {
	Servers []*Server `json:"list"`
	Pagination
}

// ServerDefaultCode 默认服务端的标识
const ServerDefaultCode = "default"
