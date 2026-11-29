package admin

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
)

type BindOauthForm struct {
	Op string `json:"op" binding:"required" validate:"required,lte=32"`
}

type OauthConfirmForm struct {
	Code string `json:"code" binding:"required"`
}
type UnBindOauthForm struct {
	Op string `json:"op" binding:"required" validate:"required,lte=32"`
}
type OauthForm struct {
	Id           uint   `json:"id"`
	Op           string `json:"op" validate:"omitempty,lte=32"`
	OauthType    string `json:"oauth_type" validate:"required,lte=32"`
	Issuer       string `json:"issuer" validate:"omitempty,url,lte=512"`
	Scopes       string `json:"scopes" validate:"omitempty,lte=512"`
	ClientId     string `json:"client_id" validate:"required,lte=255"`
	ClientSecret string `json:"client_secret" validate:"required,lte=512"`
	AutoRegister *bool  `json:"auto_register"`
	PkceEnable   *bool  `json:"pkce_enable"`
	PkceMethod   string `json:"pkce_method" validate:"omitempty,lte=16"`
}

func (of *OauthForm) ToOauth() *model.Oauth {
	autoRegister := of.AutoRegister
	if autoRegister == nil {
		// 默认关闭自动注册, 避免产生 NULL 数据导致 OAuth 登录流程空指针 panic
		f := false
		autoRegister = &f
	}
	oa := &model.Oauth{
		Op:           of.Op,
		OauthType:    of.OauthType,
		ClientId:     of.ClientId,
		ClientSecret: of.ClientSecret,
		AutoRegister: autoRegister,
		Issuer:       of.Issuer,
		Scopes:       of.Scopes,
		PkceEnable:   of.PkceEnable,
		PkceMethod:   of.PkceMethod,
	}
	oa.Id = of.Id
	return oa
}
