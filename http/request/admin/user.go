package admin

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
)

type UserForm struct {
	Id       uint   `json:"id"`
	Username string `json:"username" validate:"required,gte=2,lte=32"`
	Email    string `json:"email" validate:"omitempty,lte=255"` //validate:"required,email" email不强制
	//Password string           `json:"password" validate:"required,gte=4,lte=20"`
	Nickname string `json:"nickname" validate:"omitempty,lte=64"`
	// Password 仅创建用户时使用; 为空时由服务端生成随机密码
	Password string `json:"password" validate:"omitempty,gte=8,lte=32"`
	Avatar   string `json:"avatar" validate:"omitempty,lte=512"`
	GroupId  uint   `json:"group_id" validate:"required"`
	// ServerId 账号归属服务端; 0 仅对全局超级管理员有效, 普通账号由服务端自动归入默认服务端
	// 使用指针区分"未提交该字段(保持原归属)"与"显式设置为 0(全局)"
	ServerId *uint            `json:"server_id"`
	IsAdmin  *bool            `json:"is_admin" `
	Status   model.StatusCode `json:"status" validate:"required,gte=1,lte=2"`
	Remark   string           `json:"remark" validate:"omitempty,lte=1024"`
}

func (uf *UserForm) FromUser(user *model.User) *UserForm {
	uf.Id = user.Id
	uf.Username = user.Username
	uf.Nickname = user.Nickname
	uf.Email = user.Email
	uf.Avatar = user.Avatar
	uf.GroupId = user.GroupId
	sid := user.ServerId
	uf.ServerId = &sid
	uf.IsAdmin = user.IsAdmin
	uf.Status = user.Status
	uf.Remark = user.Remark
	return uf
}

// ServerIdValue 返回提交的 server_id, 未提交时返回 0
func (uf *UserForm) ServerIdValue() uint {
	if uf.ServerId == nil {
		return 0
	}
	return *uf.ServerId
}

func (uf *UserForm) ToUser() *model.User {
	user := &model.User{}
	user.Id = uf.Id
	user.Username = uf.Username
	user.Nickname = uf.Nickname
	user.Email = uf.Email
	user.Avatar = uf.Avatar
	user.GroupId = uf.GroupId
	if uf.ServerId != nil {
		user.ServerId = *uf.ServerId
	}
	user.IsAdmin = uf.IsAdmin
	user.Status = uf.Status
	user.Remark = uf.Remark
	return user
}

type PageQuery struct {
	Page     uint `form:"page"`
	PageSize uint `form:"page_size"`
}

type UserQuery struct {
	PageQuery
	Username string `form:"username"`
	// ServerId 仅全局超管可用: 按服务端筛选账号
	ServerId uint `form:"server_id"`
}
type UserPasswordForm struct {
	Id       uint   `json:"id" validate:"required"`
	Password string `json:"password" validate:"required,gte=8,lte=32"`
}

type ChangeCurPasswordForm struct {
	// OAuth/LDAP 用户本地密码为空时无需旧密码, 由控制器按账号状态决定是否必填。
	OldPassword string `json:"old_password" validate:"omitempty,gte=4,lte=32"`
	NewPassword string `json:"new_password" validate:"required,gte=8,lte=32"`
}
type GroupUsersQuery struct {
	IsMy   int  `json:"is_my"`
	UserId uint `json:"user_id"`
}

type RegisterForm struct {
	Username        string `json:"username" validate:"required,gte=2,lte=32"`
	Email           string `json:"email" validate:"omitempty,lte=255"` // validate:"required,email"
	Password        string `json:"password" validate:"required,gte=8,lte=32"`
	ConfirmPassword string `json:"confirm_password" validate:"required,gte=8,lte=32"`
	// 失败次数达到阈值后需要携带验证码, 可选字段
	Captcha   string `json:"captcha,omitempty" validate:"omitempty,lte=64"`
	CaptchaId string `json:"captcha_id,omitempty" validate:"omitempty,lte=128"`
}

type UserTokenBatchDeleteForm struct {
	Ids []uint `json:"ids" validate:"required"`
}
