package service

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type ServerCmdService struct{}

// List 命令列表, 可附加过滤条件
func (is *ServerCmdService) List(page, pageSize uint, where ...func(tx *gorm.DB) *gorm.DB) (res *model.ServerCmdList) {
	res = &model.ServerCmdList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.ServerCmd{})
	if len(where) > 0 && where[0] != nil {
		tx = where[0](tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.ServerCmds)
	return
}

// Info
func (is *ServerCmdService) Info(id uint) *model.ServerCmd {
	u := &model.ServerCmd{}
	DB.Where("id = ?", id).First(u)
	return u
}

// Delete
func (is *ServerCmdService) Delete(u *model.ServerCmd) error {
	return DB.Delete(u).Error
}

// Create
func (is *ServerCmdService) Create(u *model.ServerCmd) error {
	u.Id = 0
	res := DB.Create(u).Error
	return res
}

// SendCmd 发送命令(本机 hbbs/hbbr)
func (is *ServerCmdService) SendCmd(port int, cmd string, arg string) (string, error) {
	return is.SendCmdTo("", port, cmd, arg)
}

// SendCmdTo 向指定主机的 hbbs/hbbr 控制台发送命令, host 为空表示本机(先 v6 后 v4)
func (is *ServerCmdService) SendCmdTo(host string, port int, cmd string, arg string) (string, error) {
	if port <= 0 || port > 65535 {
		return "", fmt.Errorf("invalid console port: %d", port)
	}
	//组装命令; 命令与参数剥离换行符, 防止向 hbbs/hbbr 控制台注入第二条命令
	cmd = strings.TrimSpace(sanitizeCmdArg(cmd))
	arg = strings.TrimSpace(sanitizeCmdArg(arg))
	if cmd == "" {
		return "", fmt.Errorf("command is empty")
	}
	if arg != "" {
		cmd = cmd + " " + arg
	}
	host = strings.TrimSpace(host)
	if host != "" {
		// 远端服务端: 按主机地址直连 (支持 IPv4/IPv6/域名)
		return is.sendToAddr("tcp", net.JoinHostPort(host, strconv.Itoa(port)), cmd)
	}
	res, err := is.SendSocketCmd("v6", port, cmd)
	if err == nil {
		return res, nil
	}
	//v6连接失败，尝试v4
	res, err = is.SendSocketCmd("v4", port, cmd)
	if err == nil {
		return res, nil
	}
	return "", err
}

// sendToAddr 建立连接并执行控制台命令
func (is *ServerCmdService) sendToAddr(network, address, cmd string) (string, error) {
	conn, err := net.DialTimeout(network, address, 2*time.Second)
	if err != nil {
		Logger.Debugf("connect to %s failed: %v", address, err)
		return "", err
	}
	defer conn.Close()
	return is.execConsole(conn, address, cmd)
}

// execConsole 在已建立的连接上发送命令并读取返回
func (is *ServerCmdService) execConsole(conn net.Conn, address, cmd string) (string, error) {
	//设置整体超时, 避免长时间阻塞
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	//发送命令
	_, err := conn.Write([]byte(cmd))
	if err != nil {
		Logger.Debugf("send cmd to %s failed: %v", address, err)
		return "", err
	}
	//读取返回(循环读至对端关闭或超时, 避免单次 Read 截断响应)
	buf := make([]byte, 4096)
	var sb strings.Builder
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			sb.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	return sb.String(), nil
}

// sanitizeCmdArg 剥离命令/参数中的换行与回车
func sanitizeCmdArg(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// SendSocketCmd
func (is *ServerCmdService) SendSocketCmd(ty string, port int, cmd string) (string, error) {
	addr := "[::1]"
	tcp := "tcp6"
	if ty == "v4" {
		tcp = "tcp"
		addr = "127.0.0.1"
	}
	conn, err := net.Dial(tcp, fmt.Sprintf("%s:%v", addr, port))
	if err != nil {
		Logger.Debugf("%s connect to id server failed: %v", ty, err)
		return "", err
	}
	defer conn.Close()
	return is.execConsole(conn, fmt.Sprintf("%s:%d", addr, port), cmd)
}

func (is *ServerCmdService) Update(f *model.ServerCmd) error {
	// 使用 Select 允许将字段更新为空字符串(Updates 结构体默认忽略零值)
	return DB.Model(&model.ServerCmd{}).Where("id = ?", f.Id).
		Select("cmd", "alias", "option", "explain", "target").Updates(f).Error
}
