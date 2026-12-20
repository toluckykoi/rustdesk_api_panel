package model

type ServerCmd struct {
	IdModel
	ServerId uint   `json:"server_id" gorm:"default:0;not null;index"`
	Cmd      string `json:"cmd" gorm:"default:'';not null;"`
	Alias    string `json:"alias" gorm:"default:'';not null;"`
	Option   string `json:"option" gorm:"default:'';not null;"`
	Explain  string `json:"explain" gorm:"default:'';not null;"`
	Target   string `json:"target" gorm:"default:'';not null;"`
	TimeModel
}

type ServerCmdList struct {
	ServerCmds []*ServerCmd `json:"list"`
	Pagination
}

const (
	ServerCmdTargetIdServer    = "21115"
	ServerCmdTargetRelayServer = "21117"
)

// SysIdServerCmds hbbs(ID server) 内置命令
var SysIdServerCmds = []*ServerCmd{
	{Cmd: "h", Option: "", Explain: "show help", Target: ServerCmdTargetIdServer},
	{Cmd: "relay-servers", Alias: "rs", Option: "<separated by ,>", Explain: "set or show relay servers, e.g. host1,host2", Target: ServerCmdTargetIdServer},
	{Cmd: "reload-geo", Alias: "rg", Option: "", Explain: "reload geo database (not implemented in some server versions)", Target: ServerCmdTargetIdServer},
	{Cmd: "ip-blocker", Alias: "ib", Option: "[<ip>|<number>] [-]", Explain: "show blocked ip list, check/unblock ip (ip -), or page by number", Target: ServerCmdTargetIdServer},
	{Cmd: "ip-changes", Alias: "ic", Option: "[<id>|<number>] [-]", Explain: "show ip change history of id (id - to remove), or page by number", Target: ServerCmdTargetIdServer},
	{Cmd: "always-use-relay", Alias: "aur", Option: "[y|n]", Explain: "set or show whether always use relay", Target: ServerCmdTargetIdServer},
	{Cmd: "test-geo", Alias: "tg", Option: "<ip1> <ip2>", Explain: "test geo of two ips", Target: ServerCmdTargetIdServer},
	{Cmd: "must-login", Alias: "ml", Option: "[y|n]", Explain: "set or show whether login is required (server fork)", Target: ServerCmdTargetIdServer},
}

var SysRelayServerCmds = []*ServerCmd{
	{Cmd: "h", Option: "", Explain: "show help", Target: ServerCmdTargetRelayServer},
	{Cmd: "blacklist-add", Alias: "ba", Option: "<ip>", Explain: "add ip(s) to blacklist, separated by |", Target: ServerCmdTargetRelayServer},
	{Cmd: "blacklist-remove", Alias: "br", Option: "<ip|all>", Explain: "remove ip(s) from blacklist, separated by |, or all", Target: ServerCmdTargetRelayServer},
	{Cmd: "blacklist", Alias: "b", Option: "[<ip>]", Explain: "show blacklist or check ip", Target: ServerCmdTargetRelayServer},
	{Cmd: "blocklist-add", Alias: "Ba", Option: "<ip>", Explain: "add ip(s) to blocklist, separated by |", Target: ServerCmdTargetRelayServer},
	{Cmd: "blocklist-remove", Alias: "Br", Option: "<ip|all>", Explain: "remove ip(s) from blocklist, separated by |, or all", Target: ServerCmdTargetRelayServer},
	{Cmd: "blocklist", Alias: "B", Option: "[<ip>]", Explain: "show blocklist or check ip", Target: ServerCmdTargetRelayServer},
	{Cmd: "downgrade-threshold", Alias: "dt", Option: "[value]", Explain: "set or show downgrade threshold", Target: ServerCmdTargetRelayServer},
	{Cmd: "downgrade-start-check", Alias: "t", Option: "[value(second)]", Explain: "set or show downgrade start check seconds", Target: ServerCmdTargetRelayServer},
	{Cmd: "limit-speed", Alias: "ls", Option: "[value(Mb/s)]", Explain: "set or show speed limit (Mb/s)", Target: ServerCmdTargetRelayServer},
	{Cmd: "total-bandwidth", Alias: "tb", Option: "[value(Mb/s)]", Explain: "set or show total bandwidth (Mb/s)", Target: ServerCmdTargetRelayServer},
	{Cmd: "single-bandwidth", Alias: "sb", Option: "[value(Mb/s)]", Explain: "set or show single connection bandwidth (Mb/s)", Target: ServerCmdTargetRelayServer},
	{Cmd: "usage", Alias: "u", Option: "", Explain: "show relay usage", Target: ServerCmdTargetRelayServer},
}
