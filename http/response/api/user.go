package api

import (
	"encoding/json"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

/*
	pub enum UserStatus {
	    Disabled = 0,
	    Normal = 1,
	    Unverified = -1,
	}
*/

/*
UserPayload
String name = ”;
String display_name = ”;
String avatar = ”;
String email = ”;
String note = ”;
UserStatus status; // rustdesk: 0=Disabled, 1=Normal, -1=Unverified
bool isAdmin = false;
*/
type UserPayload struct {
	Name        string                 `json:"name"`
	DisplayName string                 `json:"display_name"`
	Avatar      string                 `json:"avatar"`
	Email       string                 `json:"email"`
	Note        string                 `json:"note"`
	IsAdmin     *bool                  `json:"is_admin"`
	Status      int                    `json:"status"`
	Info        map[string]interface{} `json:"info"`
}

func (up *UserPayload) FromUser(user *model.User) *UserPayload {
	up.Name = user.Username
	up.DisplayName = user.Nickname
	up.Avatar = user.Avatar
	up.Email = user.Email
	up.Note = user.Remark
	up.IsAdmin = user.IsAdmin
	// rustdesk 客户端(含 Rust 端 serde_repr)只认 0=禁用/1=正常/-1=未验证
	if user.Status == model.COMMON_STATUS_ENABLE {
		up.Status = 1
	} else {
		up.Status = 0
	}
	up.Info = map[string]interface{}{}
	return up
}

/*
	class HttpType {
	  static const kAuthReqTypeAccount = "account";
	  static const kAuthReqTypeMobile = "mobile";
	  static const kAuthReqTypeSMSCode = "sms_code";
	  static const kAuthReqTypeEmailCode = "email_code";
	  static const kAuthReqTypeTfaCode = "tfa_code";

	  static const kAuthResTypeToken = "access_token";
	  static const kAuthResTypeEmailCheck = "email_check";
	  static const kAuthResTypeTfaCheck = "tfa_check";
	}
*/
type LoginRes struct {
	Type        string      `json:"type"`
	AccessToken string      `json:"access_token"`
	User        UserPayload `json:"user"`
	Secret      string      `json:"secret,omitempty"`
	TfaType     string      `json:"tfa_type,omitempty"`
}

// LoginResWithBody 在顶层保留 LoginRes 字段(兼容 webclient)的同时,
// 提供 rustdesk 桌面客户端要求的 {"body": "<json string>"} 包装
// (src/hbbs_http/account.rs OidcSession::query)。
type LoginResWithBody struct {
	LoginRes
	Body string `json:"body"`
}

// WithBody 生成带 body 包装的响应
func (lr *LoginRes) WithBody() *LoginResWithBody {
	b, _ := json.Marshal(lr)
	return &LoginResWithBody{LoginRes: *lr, Body: string(b)}
}
