package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

type UserToken struct {
}

// List 列表
// @Tags 登录凭证
// @Summary 登录凭证列表
// @Description 登录凭证列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Param user_id query int false "用户ID"
// @Success 200 {object} response.Response{data=model.UserTokenList}
// @Failure 500 {object} response.Response
// @Router /admin/user_token/list [get]
// @Security token
func (ct *UserToken) List(c *gin.Context) {
	query := &admin.LoginTokenQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	sid, all := service.AllService.ServerService.Scope(c)
	res := service.AllService.UserService.TokenList(query.Page, query.PageSize, func(tx *gorm.DB) {
		if !all {
			tx.Where("user_id in (select id from users where server_id = ?)", sid)
		} else if query.ServerId > 0 {
			tx.Where("user_id in (select id from users where server_id = ?)", query.ServerId)
		}
		if query.UserId > 0 {
			tx.Where("user_id = ?", query.UserId)
		}
		tx.Order("id desc")
	})
	// 脱敏: 列表不返回完整 token, 防止会话凭证被明文查看/冒用
	for i := range res.UserTokens {
		res.UserTokens[i].Token = maskToken(res.UserTokens[i].Token)
	}
	response.Success(c, res)
}

// maskToken token 脱敏, 仅保留前 8 位便于辨识
func maskToken(t string) string {
	if len(t) <= 8 {
		return "******"
	}
	return t[:8] + "******"
}

// Delete 删除
// @Tags 登录凭证
// @Summary 登录凭证删除
// @Description 登录凭证删除
// @Accept  json
// @Produce  json
// @Param body body model.UserToken true "登录凭证信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user_token/delete [post]
// @Security token
func (ct *UserToken) Delete(c *gin.Context) {
	f := &model.UserToken{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	id := f.Id
	errList := global.Validator.ValidVar(c, id, "required,gt=0")
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	l := service.AllService.UserService.TokenInfoById(f.Id)
	if l.Id == 0 || !service.AllService.ServerService.UserInScope(c, l.UserId) {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if !service.AllService.UserService.IsAdmin(u) && l.UserId != u.Id {
		response.Fail(c, 101, response.TranslateMsg(c, "NoAccess"))
		return
	}
	err := service.AllService.UserService.DeleteToken(l)
	if err == nil {
		response.Success(c, nil)
		return
	}
	response.Fail(c, 101, err.Error())
}

// BatchDelete 批量删除
// @Tags 登录凭证
// @Summary 登录凭证批量删除
// @Description 登录凭证批量删除
// @Accept  json
// @Produce  json
// @Param body body admin.UserTokenBatchDeleteForm true "登录凭证信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user_token/batchDelete [post]
// @Security token
func (ct *UserToken) BatchDelete(c *gin.Context) {
	f := &admin.UserTokenBatchDeleteForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	ids := f.Ids
	if len(ids) == 0 || len(ids) > 10000 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	sid, all := service.AllService.ServerService.Scope(c)
	if !all {
		list := service.AllService.UserService.TokenList(1, 10000, func(tx *gorm.DB) {
			tx.Select("id")
			tx.Where("id in ?", ids)
			tx.Where("user_id in (select id from users where server_id = ?)", sid)
		})
		ids = make([]uint, 0, len(list.UserTokens))
		for _, v := range list.UserTokens {
			ids = append(ids, v.Id)
		}
		if len(ids) == 0 {
			response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
			return
		}
	}
	err := service.AllService.UserService.BatchDeleteUserToken(ids)
	if err == nil {
		response.Success(c, nil)
		return
	}
	response.Fail(c, 101, err.Error())
}
