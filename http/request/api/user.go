package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

/*
*

	message LoginRequest {
	  string username = 1;
	  bytes password = 2;
	  string my_id = 4;
	  string my_name = 5;
	  OptionMessage option = 6;
	  oneof union {
	    FileTransfer file_transfer = 7;
	    PortForward port_forward = 8;
	  }
	  bool video_ack_required = 9;
	  uint64 session_id = 10;
	  string version = 11;
	  OSLogin os_login = 12;
	  string my_platform = 13;
	  bytes hwid = 14;
	}
*/

type DeviceInfoInLogin struct {
	Name string `json:"name" label:"name"`
	Os   string `json:"os" label:"os"`
	Type string `json:"type" label:"type"`
}

type LoginForm struct {
	AutoLogin  bool              `json:"autoLogin" label:"自动登录"`
	DeviceInfo DeviceInfoInLogin `json:"deviceInfo" label:"设备信息"`
	Id         string            `json:"id"  label:"id"`
	Type       string            `json:"type"  label:"type"`
	Uuid       string            `json:"uuid"  label:"uuid"`
	Username   string            `json:"username" validate:"required,gte=2,lte=32" label:"用户名"`
	Password   string            `json:"password,omitempty" validate:"gte=4,lte=32" label:"密码"`
	// 失败次数达到阈值后需要携带验证码(与 admin 登录一致), 可选字段,
	// rustdesk 客户端不支持验证码时, 该 IP/账号会等待窗口期过后才能继续登录
	Captcha   string `json:"captcha,omitempty" label:"验证码"`
	CaptchaId string `json:"captcha_id,omitempty" label:"验证码ID"`
}

type UserListQuery struct {
	Page       uint   `json:"current" form:"current" label:"页码"`
	PageSize   uint   `json:"pageSize" form:"pageSize" label:"每页数量"`
	Status     int    `json:"status" form:"status" label:"状态"`
	Accessible string `json:"accessible" form:"accessible"`
}

type PeerListQuery struct {
	Page       uint   `json:"current" form:"current" label:"页码"`
	PageSize   uint   `json:"pageSize" form:"pageSize" label:"每页数量"`
	Status     int    `json:"status" form:"status" label:"状态"`
	Accessible string `json:"accessible" form:"accessible"`
}

// ResolvePage 兼容客户端分页参数: rustdesk 客户端发送 current/pageSize,
// 旧调用方可能仍在使用 page/pageSize。返回兜底后的分页参数。
func ResolvePage(c *gin.Context, page, pageSize uint) (uint, uint) {
	if page == 0 {
		if v, err := strconv.ParseUint(c.Query("page"), 10, 32); err == nil {
			page = uint(v)
		}
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 100
	}
	// 限制单页上限, 防止 pageSize 传超大值全表加载
	if pageSize > 500 {
		pageSize = 500
	}
	return page, pageSize
}
