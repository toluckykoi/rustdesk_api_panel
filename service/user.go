package service

import (
	"errors"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
)

type UserService struct {
}

// InfoById 根据用户id取用户信息
func (us *UserService) InfoById(id uint) *model.User {
	u := &model.User{}
	DB.Where("id = ?", id).First(u)
	return u
}

// InfoByUsername 根据用户名取用户信息
func (us *UserService) InfoByUsername(un string) *model.User {
	u := &model.User{}
	DB.Where("username = ?", un).First(u)
	if u.Id == 0 {
		// 兼容历史大写用户名与 SQLite 默认大小写敏感的差异
		if normalized := us.formatUsername(un); normalized != "" {
			DB.Where("LOWER(username) = ?", normalized).First(u)
		}
	}
	return u
}

// InfoByEmail 根据邮箱取用户信息
func (us *UserService) InfoByEmail(email string) *model.User {
	u := &model.User{}
	if email = strings.TrimSpace(email); email == "" {
		return u
	}
	// 邮箱匹配忽略大小写, 与 OAuth 回调中的小写规范化保持一致
	DB.Where("LOWER(email) = ?", strings.ToLower(email)).First(u)
	return u
}

// InfoByOpenid 根据openid取用户信息
func (us *UserService) InfoByOpenid(openid string) *model.User {
	u := &model.User{}
	DB.Where("openid = ?", openid).First(u)
	return u
}

// InfoByUsernamePassword 根据用户名密码取用户信息
func (us *UserService) InfoByUsernamePassword(username, password string) *model.User {
	if Config.Ldap.Enable {
		u, err := AllService.LdapService.Authenticate(username, password)
		if err == nil {
			return u
		}
		Logger.Errorf("LDAP authentication failed, %v", err)
		// 仅 LDAP 未启用/用户不在 LDAP 中/目录服务不可达时才允许本地密码兜底;
		// 密码错误、账号被禁用、不在允许组等明确拒绝必须生效, 否则可用本地旧密码绕过 LDAP 策略
		if !errors.Is(err, ErrLdapUserNotFound) && !errors.Is(err, ErrLdapNotEnabled) &&
			!errors.Is(err, ErrLdapConnectFailed) {
			return &model.User{}
		}
		Logger.Warn("Fallback to local database")
	}
	// 本地查询兼容历史大写用户名/首尾空格, 小写规范化匹配与注册保持一致
	u := us.InfoByUsername(username)
	if u.Id == 0 {
		// 用户不存在时也执行一次 bcrypt 比较, 拉平时序, 防止通过响应时间枚举用户名
		utils.DummyVerifyPassword(password)
		return u
	}
	ok, newHash, err := utils.VerifyPassword(u.Password, password)
	if err != nil || !ok {
		return &model.User{}
	}
	if newHash != "" {
		DB.Model(u).Update("password", newHash)
		u.Password = newHash
	}
	return u
}

// InfoByAccesstoken 根据accesstoken取用户信息
// 安全: user_tokens.token 存储的是 sha256 摘要, 这里对传入 token 先哈希再查询
func (us *UserService) InfoByAccessToken(token string) (*model.User, *model.UserToken) {
	u := &model.User{}
	ut := &model.UserToken{}
	if token == "" {
		return u, ut
	}
	DB.Where("token = ?", utils.HashToken(token)).First(ut)
	if ut.Id == 0 {
		return u, ut
	}
	// 过期时间为 0 的历史/异常记录不能视为永久有效
	if ut.UserId == 0 || ut.ExpiredAt <= 0 || ut.ExpiredAt < time.Now().Unix() {
		return &model.User{}, ut
	}
	DB.Where("id = ?", ut.UserId).First(u)
	return u, ut
}

// GenerateToken 生成token
func (us *UserService) GenerateToken(u *model.User) string {
	if len(Jwt.Key) > 0 {
		return Jwt.GenerateToken(u.Id)
	}
	// 兜底使用 crypto/rand 随机串, 不再用可预测的 MD5(用户名+时间)
	return utils.RandomString(48)
}

// Login 登录
// 安全: 数据库只保存 token 的 sha256 摘要, 明文 token 仅在登录响应中返回一次
func (us *UserService) Login(u *model.User, llog *model.LoginLog) (*model.UserToken, string) {
	// 所有登录入口(OAuth 兑换/注册后自动登录等)最终都到这里, 统一拦截已删除/禁用用户,
	// 避免某个调用方漏调 CheckUserEnable 时仍签发令牌
	if u == nil || u.Id == 0 || !us.CheckUserEnable(u) || llog == nil {
		return nil, ""
	}
	// 账号所属服务端被禁用时不允许登录(全局超级管理员不受限)
	if !AllService.ServerService.UserServerEnabled(u) {
		return nil, ""
	}
	// 统一以登录用户为准, 避免调用方漏填/填错 UserId 造成日志归属错误
	llog.UserId = u.Id
	// 记录登录所属服务端; 调用方显式指定(如从 /s/:code/ 登录)时保留指定值
	if llog.ServerId == 0 {
		llog.ServerId = AllService.ServerService.ForUser(u).Id
	}
	// 清理该用户已过期的令牌, 避免反复登录/长期运行后 user_tokens 无限增长
	DB.Where("user_id = ? and expired_at < ?", u.Id, time.Now().Unix()).Delete(&model.UserToken{})
	token := us.GenerateToken(u)
	if token == "" {
		Logger.Error("generate user token failed: empty token")
		return nil, ""
	}
	ut := &model.UserToken{
		UserId:     u.Id,
		Token:      utils.HashToken(token),
		DeviceUuid: llog.Uuid,
		DeviceId:   llog.DeviceId,
		ExpiredAt:  us.UserTokenExpireTimestamp(),
	}
	if err := DB.Create(ut).Error; err != nil {
		Logger.Errorf("create user token failed: %v", err)
		return nil, ""
	}
	llog.UserTokenId = ut.Id
	DB.Create(llog)
	if llog.Uuid != "" {
		AllService.PeerService.UuidBindUserId(llog.DeviceId, llog.Uuid, u.Id, llog.ServerId)
	}
	// 注意: ut.Token 是入库的 sha256 摘要, 必须把明文 token 单独返回给客户端,
	// 否则客户端拿摘要再请求时会被二次哈希, 导致登录后所有请求 401
	return ut, token
}

// CurUser 获取当前用户
func (us *UserService) CurUser(c *gin.Context) *model.User {
	user, _ := c.Get("curUser")
	u, ok := user.(*model.User)
	if !ok {
		return nil
	}
	return u
}

// ListByGroupIdAndServer 按组与服务端取用户列表
func (us *UserService) ListByGroupIdAndServer(groupId uint, serverId uint, page, pageSize uint) (res *model.UserList) {
	res = us.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("group_id = ? and server_id = ?", groupId, serverId)
	})
	return
}

// ListIdAndNameByGroupIdAndServer 按组与服务端取用户id和用户名
func (us *UserService) ListIdAndNameByGroupIdAndServer(groupId uint, serverId uint) (res []*model.User) {
	DB.Model(&model.User{}).Where("group_id = ? and server_id = ?", groupId, serverId).Select("id, username").Find(&res)
	return
}

func (us *UserService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.UserList) {
	res = &model.UserList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.User{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Users)
	return
}

func (us *UserService) ListByIds(ids []uint) (res []*model.User) {
	DB.Where("id in ?", ids).Find(&res)
	return res
}

// ListByGroupId 根据组id取用户列表
func (us *UserService) ListByGroupId(groupId, page, pageSize uint) (res *model.UserList) {
	res = us.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("group_id = ?", groupId)
	})
	return
}

// ListIdsByGroupId 根据组id取用户id列表
func (us *UserService) ListIdsByGroupId(groupId uint) (ids []uint) {
	DB.Model(&model.User{}).Where("group_id = ?", groupId).Pluck("id", &ids)
	return ids

}

// ListIdAndNameByGroupId 根据组id取用户id和用户名列表
func (us *UserService) ListIdAndNameByGroupId(groupId uint) (res []*model.User) {
	DB.Model(&model.User{}).Where("group_id = ?", groupId).Select("id, username").Find(&res)
	return res
}

// CheckUserEnable 判断用户是否禁用
func (us *UserService) CheckUserEnable(u *model.User) bool {
	return u != nil && u.Status == model.COMMON_STATUS_ENABLE
}

// Create 创建
func (us *UserService) Create(u *model.User) error {
	if u == nil {
		return errors.New("UserNotFound")
	}
	// 主键由数据库生成, 避免客户端提交 id 撞上已有用户
	u.Id = 0
	// The initial username should be formatted, and the username should be unique
	// 必须先规范化再查重, 否则 " Alice " 这类输入会绕过重名检查
	u.Username = us.formatUsername(u.Username)
	if u.Username == "" {
		return errors.New("UsernameRequired")
	}
	// 非管理员账号必须归属某个服务端, 未指定时归入默认服务端
	if u.ServerId == 0 && !us.IsAdmin(u) {
		u.ServerId = AllService.ServerService.DefaultServerId()
	}
	if us.IsUsernameExists(u.Username) {
		return errors.New("UsernameExists")
	}
	// 空密码经 bcrypt 会变成""的合法摘要, 等于允许空密码登录
	if u.Password == "" {
		return errors.New("PasswordRequired")
	}
	var err error
	u.Password, err = utils.EncryptPassword(u.Password)
	if err != nil {
		return err
	}
	res := DB.Create(u).Error
	return res
}

// GetUuidByToken 根据token和user取uuid(token 以 sha256 摘要匹配)
func (us *UserService) GetUuidByToken(u *model.User, token string) string {
	ut := &model.UserToken{}
	err := DB.Where("user_id = ? and token = ?", u.Id, utils.HashToken(token)).First(ut).Error
	if err != nil {
		return ""
	}
	return ut.DeviceUuid
}

// Logout 退出登录 -> 删除token, 解绑uuid
func (us *UserService) Logout(u *model.User, token string) error {
	uuid := us.GetUuidByToken(u, token)
	err := DB.Where("user_id = ? and token = ?", u.Id, utils.HashToken(token)).Delete(&model.UserToken{}).Error
	if err != nil {
		return err
	}
	if uuid != "" {
		// 同一设备可能有多条会话(如桌面端/网页端重复登录), 只有该 uuid 的
		// 全部令牌都删除后才解绑设备, 否则退出其中一个会话会把仍在线设备从账号下移除。
		var remain int64
		DB.Model(&model.UserToken{}).Where("user_id = ? and device_uuid = ?", u.Id, uuid).Count(&remain)
		if remain == 0 {
			AllService.PeerService.UuidUnbindUserId(uuid, u.Id)
		}
	}
	return nil
}

// Delete 删除用户和oauth信息
// actor 为发起操作的用户, 全局超级管理员可以越过"服务端最后一名管理员"保护,
// 否则服务端里的账号永远无法清空(最后一个管理员不可删), 而"有用户的服务端不可删",
// 会导致该服务端永远无法删除。
func (us *UserService) Delete(u *model.User, actor *model.User) error {
	if u == nil || u.Id == 0 {
		return errors.New("UserNotFound")
	}
	current := us.InfoById(u.Id)
	if current.Id == 0 {
		return errors.New("UserNotFound")
	}
	// 串行化管理员变更, 防止两个管理员并发互相删除/降级, 都通过“最后管理员”检查
	Lock.Lock("user_admin_change")
	defer Lock.UnLock("user_admin_change")
	current = us.InfoById(u.Id)
	if current.Id == 0 {
		return errors.New("UserNotFound")
	}
	superActor := AllService.ServerService.IsSuperAdmin(actor)
	// 只有启用状态的管理员才计入"最后管理员"保护; 删除一个已禁用的管理员
	// 不会让系统失去可用管理员。以数据库中的状态为准, 不信任调用方传入的对象。
	if !superActor && us.IsAdmin(current) && current.Status == model.COMMON_STATUS_ENABLE &&
		us.getEnabledAdminCountFor(current.ServerId) <= 1 {
		return errors.New("The last admin user cannot be deleted")
	}
	if AllService.ServerService.IsSuperAdmin(current) && current.Status == model.COMMON_STATUS_ENABLE && us.getEnabledSuperAdminCount() <= 1 {
		return errors.New("The last super admin cannot be deleted")
	}
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	// 删除用户
	if err := tx.Delete(u).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 删除关联的登录令牌, 避免残留令牌记录
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.UserToken{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 删除登录日志: 其中记录了 device_id/uuid, 保留会让已删除用户的设备
	// 在下次 SysInfo 上报时被重新关联到不存在的 user_id, 导致设备无法被新用户绑定。
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.LoginLog{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 删除关联的 OAuth 信息
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.UserThird{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	//  删除关联的ab
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.AddressBook{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 删除用户标签
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.Tag{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 删除分享记录, 避免残留指向已删除设备的分享
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.ShareRecord{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 清理"分享给该用户"的地址簿规则, 避免 to_id 指向已删除用户
	if err := tx.Where("type = ? and to_id = ?", model.ShareAddressBookRuleTypePersonal, u.Id).
		Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 默认地址簿(collection_id=0)的分享规则也属于该用户, 一并清理
	if err := tx.Where("user_id = ? and collection_id = 0", u.Id).
		Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 清理"其他用户分享到该用户集合"的规则, 否则删除集合后会残留孤儿规则。
	// 用子查询而不是把 id 列表拼进 IN, 避免集合数量接近 SQLite 变量上限时失败。
	if err := tx.Where("collection_id in (?)",
		tx.Model(&model.AddressBookCollection{}).Select("id").Where("user_id = ?", u.Id)).
		Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	//  删除关联的abc
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.AddressBookCollection{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	//  删除关联的abcr
	if err := tx.Where("user_id = ?", u.Id).Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit().Error; err != nil {
		return err
	}
	// 删除关联的peer
	if err := AllService.PeerService.EraseUserId(u.Id); err != nil {
		Logger.Warn("User deleted successfully, but failed to unlink peer.")
		return nil
	}
	return nil
}

// Update 更新
// actor 为发起操作的用户, 全局超级管理员可以越过"服务端最后一名管理员"保护,
// 以便调整服务端归属或清理服务端账号。
func (us *UserService) Update(u *model.User, actor *model.User) error {
	if u == nil || u.Id == 0 {
		return errors.New("UserNotFound")
	}
	Lock.Lock("user_admin_change")
	defer Lock.UnLock("user_admin_change")
	currentUser := us.InfoById(u.Id)
	if currentUser.Id == 0 {
		return errors.New("UserNotFound")
	}
	superActor := AllService.ServerService.IsSuperAdmin(actor)
	// 如果当前用户是管理员并且 IsAdmin 不为空，进行检查
	if us.IsAdmin(currentUser) && currentUser.Status == model.COMMON_STATUS_ENABLE {
		// 按用户所属服务端统计: 全局超管(server_id=0)统计全局管理员, 服务端管理员统计本服务端
		adminCount := us.getEnabledAdminCountFor(currentUser.ServerId)
		// 如果这是唯一启用的管理员，确保不能禁用或取消管理员权限
		// 注意: IsAdmin 为 nil 表示本次不修改该字段, 不能当作"降级"
		demoting := u.IsAdmin != nil && !*u.IsAdmin
		if !superActor && adminCount <= 1 && (demoting || u.Status == model.COMMON_STATUS_DISABLED) {
			return errors.New("The last admin user cannot be disabled or demoted")
		}
		if AllService.ServerService.IsSuperAdmin(currentUser) && us.getEnabledSuperAdminCount() <= 1 && (demoting || u.Status == model.COMMON_STATUS_DISABLED) {
			return errors.New("The last super admin cannot be disabled or demoted")
		}
	}
	// 管理后台提交的是完整表单, 空字符串也应写入(允许清空昵称/邮箱/头像/备注)。
	// 该方法是管理员更新入口, 不要按“非零字段”过滤, 否则用户资料无法清空。
	updates := map[string]interface{}{
		"nickname": u.Nickname,
		"email":    u.Email,
		"avatar":   u.Avatar,
		"group_id": u.GroupId,
		"status":   u.Status,
		"remark":   u.Remark,
	}
	if u.Username != "" {
		// 与创建保持一致: 用户名统一去空格并转小写, 且不能与其它用户重复
		u.Username = us.formatUsername(u.Username)
		if u.Username == "" {
			return errors.New("UsernameRequired")
		}
		ex := &model.User{}
		DB.Where("LOWER(username) = ? and id <> ?", u.Username, u.Id).First(ex)
		if ex.Id != 0 {
			return errors.New("UsernameExists")
		}
		updates["username"] = u.Username
	}
	// nil 表示本次不修改管理员标记
	if u.IsAdmin != nil {
		updates["is_admin"] = *u.IsAdmin
	}
	// 服务端归属变更与资料更新在同一条 UPDATE 中完成, 避免分两步写入时出现
	// "资料已改、归属未改" 的不一致状态
	if u.ServerId != currentUser.ServerId {
		if u.ServerId == 0 {
			// 只有管理员才能成为全局账号
			adminAfter := us.IsAdmin(currentUser)
			if u.IsAdmin != nil {
				adminAfter = *u.IsAdmin
			}
			if !adminAfter {
				return errors.New("ServerRequired")
			}
		} else if AllService.ServerService.Info(u.ServerId).Id == 0 {
			return errors.New("ServerNotFound")
		}
		if AllService.ServerService.IsSuperAdmin(currentUser) && currentUser.Status == model.COMMON_STATUS_ENABLE &&
			u.ServerId != 0 && us.getEnabledSuperAdminCount() <= 1 {
			return errors.New("The last super admin cannot be moved")
		}
		// 移走某服务端最后一名启用的管理员会让该服务端失去管理入口
		if !superActor && us.IsAdmin(currentUser) && currentUser.Status == model.COMMON_STATUS_ENABLE &&
			us.getEnabledAdminCountFor(currentUser.ServerId) <= 1 {
			return errors.New("The last admin user cannot be moved")
		}
		updates["server_id"] = u.ServerId
	}
	if len(updates) > 0 {
		if err := DB.Model(&model.User{}).Where("id = ?", u.Id).Updates(updates).Error; err != nil {
			return err
		}
	}
	// 禁用账号时立即吊销已有会话, 否则重新启用后旧 token 会再次生效,
	// 无法通过"禁用"及时阻断被盗令牌。
	if u.Status == model.COMMON_STATUS_DISABLED {
		return us.FlushToken(u)
	}
	return nil
}

// FlushToken 清空token
func (us *UserService) FlushToken(u *model.User) error {
	return DB.Where("user_id = ?", u.Id).Delete(&model.UserToken{}).Error
}

// FlushTokenByUuid 清空token
func (us *UserService) FlushTokenByUuid(uuid string) error {
	if uuid == "" {
		// 空 uuid 是 web/admin 登录的共同特征, 不能作为批量清理条件
		return nil
	}
	return DB.Where("device_uuid = ?", uuid).Delete(&model.UserToken{}).Error
}

// FlushTokenByUuids 清空token
func (us *UserService) FlushTokenByUuids(uuids []string) error {
	valid := make([]string, 0, len(uuids))
	for _, uuid := range uuids {
		// 空 uuid 是 web/管理端令牌(登录时 Uuid 为空), 不能作为“删除该设备令牌”的条件,
		// 否则删除一台未上报 uuid 的设备会清掉所有 web 会话。
		if uuid != "" {
			valid = append(valid, uuid)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	return DB.Where("device_uuid in (?)", valid).Delete(&model.UserToken{}).Error
}

// UpdatePassword 更新密码
func (us *UserService) UpdatePassword(u *model.User, password string) error {
	if u == nil || u.Id == 0 {
		return errors.New("UserNotFound")
	}
	if password == "" {
		// 空密码经 bcrypt 会生成可登录的空密码摘要
		return errors.New("PasswordRequired")
	}
	var err error
	u.Password, err = utils.EncryptPassword(password)
	if err != nil {
		return err
	}
	res := DB.Model(&model.User{}).Where("id = ?", u.Id).Update("password", u.Password)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("UserNotFound")
	}
	err = us.FlushToken(u)
	return err
}

// IsAdmin 是否管理员
func (us *UserService) IsAdmin(u *model.User) bool {
	return u != nil && u.IsAdmin != nil && *u.IsAdmin
}

// RouteNames
func (us *UserService) RouteNames(u *model.User) []string {
	if us.IsAdmin(u) {
		return model.AdminRouteNames
	}
	return model.UserRouteNames
}

// InfoByOauthId 根据oauth的name和openId取用户信息
func (us *UserService) InfoByOauthId(op string, openId string) *model.User {
	if op == "" || openId == "" {
		return nil
	}
	ut := AllService.OauthService.UserThirdInfo(op, openId)
	if ut.Id == 0 {
		return nil
	}
	u := us.InfoById(ut.UserId)
	if u.Id == 0 {
		return nil
	}
	return u
}

// RegisterByOauth 注册(归属默认服务端)
func (us *UserService) RegisterByOauth(oauthUser *model.OauthUser, op string) (error, *model.User) {
	return us.RegisterByOauthToServer(oauthUser, op, 0)
}

// RegisterByOauthToServer 注册, serverId > 0 且存在时新用户归属该服务端,
// 否则归属默认服务端(如通过 /s/<code>/ 显式服务端发起的 OAuth 首次登录)
func (us *UserService) RegisterByOauthToServer(oauthUser *model.OauthUser, op string, serverId uint) (error, *model.User) {
	if oauthUser == nil || oauthUser.OpenId == "" {
		return errors.New("GetOauthUserInfoError"), nil
	}
	Lock.Lock("registerByOauth")
	defer Lock.UnLock("registerByOauth")
	ut := AllService.OauthService.UserThirdInfo(op, oauthUser.OpenId)
	if ut.Id != 0 {
		return nil, us.InfoById(ut.UserId)
	}
	err, oauthType := AllService.OauthService.GetTypeByOp(op)
	if err != nil {
		return err, nil
	}
	//check if this email has been registered
	email := oauthUser.Email
	// only email is not empty and verified by the oauth provider
	// 未验证的邮箱不允许按邮箱关联本地账号, 防止攻击者在 IdP 填写受害者邮箱实现账号接管
	if email != "" && oauthUser.VerifiedEmail {
		email = strings.ToLower(email)
		// update email to oauthUser, in case it contain upper case
		oauthUser.Email = email
		// call this, if find user by email, it will update the email to local database
		user, ldapErr := AllService.LdapService.GetUserInfoByEmailLocal(email)
		// If we enable ldap, and the error is not ErrLdapUserNotFound, return the error because we could not sure if the user is not found in ldap
		if !(errors.Is(ldapErr, ErrLdapNotEnabled) || errors.Is(ldapErr, ErrLdapUserNotFound) || ldapErr == nil) {
			return ldapErr, user
		}
		// 不再回退到本地邮箱匹配: 本地注册不校验邮箱归属, 攻击者可先注册
		// victim@example.com, 受害者用已验证邮箱的 OAuth 登录时会被关联到攻击者
		// 预先创建的账号(攻击者持有该账号密码), 从而接管受害者后续绑定的设备。
		// 只有 LDAP(管理员信任的数据源)返回的邮箱才允许自动关联。
		if user.Id != 0 {
			// 同一用户同一 provider 已有绑定则不再重复创建, 避免一个账号出现多条绑定记录
			ex := us.UserThirdInfo(user.Id, op)
			if ex.Id == 0 {
				ut.FromOauthUser(user.Id, oauthUser, oauthType, op)
				if err := DB.Create(ut).Error; err != nil {
					return err, nil
				}
			}
			return nil, user
		}
	}

	tx := DB.Begin()
	ut = &model.UserThird{}
	ut.FromOauthUser(0, oauthUser, oauthType, op)
	// The initial username should be formatted
	username := us.formatUsername(oauthUser.Username)
	if username == "" {
		username = "u" + utils.RandomString(8)
	}
	usernameUnique := us.GenerateUsernameByOauth(username)
	isAdmin := false
	targetServerId := AllService.ServerService.DefaultServerId()
	if serverId > 0 && AllService.ServerService.Info(serverId).Id != 0 {
		targetServerId = serverId
	}
	user := &model.User{
		Username: usernameUnique,
		GroupId:  1,
		ServerId: targetServerId,
		Status:   model.COMMON_STATUS_ENABLE,
		IsAdmin:  &isAdmin,
	}
	oauthUser.ToUser(user, false)
	// OAuth 用户本地密码保持为空(VerifyPassword 无法用空哈希登录),
	// ChangeCurPwd 依赖 IsPasswordEmptyByUser 允许其免旧密码设置本地密码。
	user.Password = ""
	if err2 := tx.Create(user).Error; err2 != nil {
		tx.Rollback()
		return err2, user
	}
	ut.UserId = user.Id
	if err2 := tx.Create(ut).Error; err2 != nil {
		tx.Rollback()
		return err2, user
	}
	if err2 := tx.Commit().Error; err2 != nil {
		return err2, user
	}
	return nil, user
}

// GenerateUsernameByOauth 生成用户名
func (us *UserService) GenerateUsernameByOauth(name string) string {
	// IdP 返回的用户名可能超长, 与本地注册的 32 字符上限保持一致
	if rs := []rune(name); len(rs) > 32 {
		name = string(rs[:32])
	}
	for us.IsUsernameExists(name) {
		if rs := []rune(name); len(rs) >= 32 {
			name = string(rs[:31])
		}
		name += strconv.Itoa(rand.Intn(10)) // Append a random digit (0-9)
	}
	return name
}

// UserThirdsByUserId
func (us *UserService) UserThirdsByUserId(userId uint) (res []*model.UserThird) {
	DB.Where("user_id = ?", userId).Find(&res)
	return res
}

func (us *UserService) UserThirdInfo(userId uint, op string) *model.UserThird {
	ut := &model.UserThird{}
	DB.Where("user_id = ? and op = ?", userId, op).First(ut)
	return ut
}

// FindLatestUserIdFromLoginLogByUuid 根据uuid和设备id查找最后登录的用户id
func (us *UserService) FindLatestUserIdFromLoginLogByUuid(uuid string, deviceId string, serverId ...uint) uint {
	llog := us.FindLatestLoginLogByDeviceIdAndUuid(deviceId, uuid, serverId...)
	if llog.UserId == 0 {
		return 0
	}
	// 历史登录日志可能指向已删除用户, 此时不能把设备关联到不存在的账号,
	// 否则设备会一直处于"已被占用"状态而无法被新用户绑定。
	if us.InfoById(llog.UserId).Id == 0 {
		return 0
	}
	return llog.UserId
}

// FindLatestLoginLogByDeviceIdAndUuid 按设备 id 与 uuid 查最近一次登录记录
func (us *UserService) FindLatestLoginLogByDeviceIdAndUuid(deviceId, uuid string, serverId ...uint) *model.LoginLog {
	llog := &model.LoginLog{}
	// 空 uuid 是 web/管理端登录, 不能作为设备身份凭据(否则可先登录时填他人设备 id,
	// 再用未认证 sysinfo 把该设备归属到自己账号)
	if uuid == "" || deviceId == "" {
		return llog
	}
	tx := DB.Where("uuid = ? and device_id = ? and is_deleted = ?", uuid, deviceId, model.IsDeletedNo)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	// 用户已在“我的登录记录”中删除的记录不再作为设备绑定/归属凭据
	tx.Order("id desc").First(llog)
	return llog
}

// FindLatestLoginLogByDeviceId 按设备 id 查最近一次登录记录(不限定 uuid),
// 用于校验未认证 sysinfo 上报的 uuid 是否属于该设备的历史登录绑定。
func (us *UserService) FindLatestLoginLogByDeviceId(deviceId string, serverId ...uint) *model.LoginLog {
	llog := &model.LoginLog{}
	if deviceId == "" {
		return llog
	}
	tx := DB.Where("device_id = ? and uuid <> '' and is_deleted = ?", deviceId, model.IsDeletedNo)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	// 只取带 uuid 且未被用户删除的登录记录: 空 uuid 的登录(如 web 管理端)不能作为设备身份凭据
	tx.Order("id desc").First(llog)
	return llog
}

// IsPasswordEmptyById 根据用户id判断密码是否为空，主要用于第三方登录的自动注册
func (us *UserService) IsPasswordEmptyById(id uint) bool {
	u := &model.User{}
	if DB.Where("id = ?", id).First(u).Error != nil {
		return false
	}
	return u.Password == ""
}

// IsPasswordEmptyByUsername 根据用户id判断密码是否为空，主要用于第三方登录的自动注册
func (us *UserService) IsPasswordEmptyByUsername(username string) bool {
	u := &model.User{}
	if DB.Where("username = ?", username).First(u).Error != nil {
		return false
	}
	return u.Password == ""
}

// IsPasswordEmptyByUser 判断密码是否为空，主要用于第三方登录的自动注册
func (us *UserService) IsPasswordEmptyByUser(u *model.User) bool {
	return us.IsPasswordEmptyById(u.Id)
}

// Register 注册, 如果用户名已存在则返回nil
func (us *UserService) Register(username string, email string, password string, status model.StatusCode) *model.User {
	isAdmin := false
	u := &model.User{
		Username: username,
		Email:    email,
		Password: password,
		GroupId:  1,
		ServerId: AllService.ServerService.DefaultServerId(),
		Status:   status,
		IsAdmin:  &isAdmin, // 自注册用户显式为普通用户, 避免依赖数据库默认值回填
	}
	err := us.Create(u)
	if err != nil {
		return nil
	}
	return u
}

func (us *UserService) TokenList(page uint, size uint, f func(tx *gorm.DB)) *model.UserTokenList {
	res := &model.UserTokenList{}
	res.Page = int64(page)
	res.PageSize = int64(size)
	tx := DB.Model(&model.UserToken{})
	if f != nil {
		f(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, size))
	tx.Find(&res.UserTokens)
	return res
}

func (us *UserService) TokenInfoById(id uint) *model.UserToken {
	ut := &model.UserToken{}
	DB.Where("id = ?", id).First(ut)
	return ut
}

func (us *UserService) DeleteToken(l *model.UserToken) error {
	return DB.Delete(l).Error
}

// Helper functions, used for formatting username
func (us *UserService) formatUsername(username string) string {
	username = strings.ReplaceAll(username, " ", "")
	username = strings.ToLower(username)
	return username
}

// Helper functions, getUserCount
func (us *UserService) getUserCount() int64 {
	var count int64
	DB.Model(&model.User{}).Count(&count)
	return count
}

// getEnabledAdminCountFor 统计启用状态的管理员数量, serverId > 0 时只统计该服务端。
// 多服务端下必须按服务端分组统计, 否则某个服务端的管理员可能被降到 0 个。
func (us *UserService) getEnabledAdminCountFor(serverId uint) int64 {
	var count int64
	tx := DB.Model(&model.User{}).Where("is_admin = ? and status = ?", true, model.COMMON_STATUS_ENABLE)
	if serverId > 0 {
		tx = tx.Where("server_id = ?", serverId)
	}
	tx.Count(&count)
	return count
}

// getEnabledSuperAdminCount 统计启用状态的全局超级管理员数量
func (us *UserService) getEnabledSuperAdminCount() int64 {
	var count int64
	DB.Model(&model.User{}).Where("is_admin = ? and server_id = 0 and status = ?", true, model.COMMON_STATUS_ENABLE).Count(&count)
	return count
}

// UserTokenExpireTimestamp 生成用户token过期时间
func (us *UserService) UserTokenExpireTimestamp() int64 {
	exp := Config.App.TokenExpire
	if exp <= 0 {
		//默认七天
		exp = 604800 * time.Second
	}
	return time.Now().Add(exp).Unix()
}

func (us *UserService) RefreshAccessToken(ut *model.UserToken) {
	ut.ExpiredAt = us.UserTokenExpireTimestamp()
	DB.Model(ut).Update("expired_at", ut.ExpiredAt)
}

func (us *UserService) AutoRefreshAccessToken(ut *model.UserToken) {
	expire := Config.App.TokenExpire
	if expire <= 0 {
		// 与 UserTokenExpireTimestamp 保持一致, 未配置时按 7 天计算
		expire = 604800 * time.Second
	}
	// 剩余有效期不足 1/3 时续期
	if ut.ExpiredAt-time.Now().Unix() < int64(expire.Seconds())/3 {
		us.RefreshAccessToken(ut)
	}
}

func (us *UserService) BatchDeleteUserToken(ids []uint) error {
	return DB.Where("id in ?", ids).Delete(&model.UserToken{}).Error
}

func (us *UserService) VerifyJWT(token string) (uint, error) {
	return Jwt.ParseToken(token)
}

// IsUsernameExists 判断用户名是否存在, it will check the internal database and LDAP(if enabled)
func (us *UserService) IsUsernameExists(username string) bool {
	return us.IsUsernameExistsLocal(username) || AllService.LdapService.IsUsernameExists(username)
}

func (us *UserService) IsUsernameExistsLocal(username string) bool {
	u := &model.User{}
	// 与登录/创建时的规范化口径一致, 避免 SQLite 下 "Alice"/"alice" 被当成两个账号
	DB.Where("LOWER(username) = ?", strings.ToLower(username)).First(u)
	if u.Id != 0 {
		return true
	}
	if normalized := us.formatUsername(username); normalized != "" {
		DB.Where("LOWER(username) = ?", normalized).First(u)
	}
	return u.Id != 0
}

func (us *UserService) IsEmailExistsLdap(email string) bool {
	return AllService.LdapService.IsEmailExists(email)
}
