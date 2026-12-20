package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type PeerService struct {
}

// FindById 根据id查找; 可选按服务端隔离
func (ps *PeerService) FindById(id string, serverId ...uint) *model.Peer {
	p := &model.Peer{}
	tx := DB.Where("id = ?", id)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	tx.First(p)
	return p
}
func (ps *PeerService) FindByUuid(uuid string, serverId ...uint) *model.Peer {
	p := &model.Peer{}
	tx := DB.Where("uuid = ?", uuid)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	tx.First(p)
	return p
}
func (ps *PeerService) InfoByRowId(id uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("row_id = ?", id).First(p)
	return p
}

// FindByUserIdAndUuid 根据用户id和uuid查找peer
func (ps *PeerService) FindByUserIdAndUuid(uuid string, userId uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("uuid = ? and user_id = ?", uuid, userId).First(p)
	return p
}

// UuidBindUserId 绑定用户id; 可选按服务端隔离
func (ps *PeerService) UuidBindUserId(deviceId string, uuid string, userId uint, serverId ...uint) {
	if deviceId == "" || uuid == "" {
		return
	}
	sid := uint(0)
	if len(serverId) > 0 {
		sid = serverId[0]
	}
	peer := ps.FindByUuid(uuid, sid)
	// 设备先于登录上报过 sysinfo 时 uuid 可能为空, 只能按设备 id 找回,
	// 并在登录成功(已认证)这一时机补写 uuid, 避免未认证接口篡改 uuid。
	if peer.RowId == 0 && deviceId != "" {
		peer = ps.FindById(deviceId, sid)
		if peer.RowId > 0 && peer.Uuid == "" {
			peer.Uuid = uuid
		}
	}
	// 如果存在则更新
	if peer.RowId > 0 {
		// uuid 会展示给同组用户, 必须同时校验设备 id, 不能凭 uuid 把别的设备绑定到当前账号
		if peer.Id != deviceId {
			return
		}
		// 设备已有 uuid 时必须与登录上报一致, 防止仅凭设备 id 把他人设备绑定到当前账号
		if peer.Uuid != "" && peer.Uuid != uuid {
			return
		}
		// 安全: uuid 会展示给同组用户, 不能凭 uuid 把已归属他人的设备改绑到当前账号
		if peer.UserId != 0 && peer.UserId != userId {
			return
		}
		peer.UserId = userId
		if peer.ServerId == 0 && sid > 0 {
			peer.ServerId = sid
		}
		ps.Update(peer)
	} else {
		// 不存在则创建
		/*if deviceId != "" {
			DB.Create(&model.Peer{
				Id:     deviceId,
				Uuid:   uuid,
				UserId: userId,
			})
		}*/
	}
}

// UuidUnbindUserId 解绑用户id, 用于用户注销
func (ps *PeerService) UuidUnbindUserId(uuid string, userId uint) {
	peer := ps.FindByUserIdAndUuid(uuid, userId)
	if peer.RowId > 0 {
		DB.Model(peer).Update("user_id", 0)
	}
}

// EraseUserId 清除用户id, 用于用户删除
func (ps *PeerService) EraseUserId(userId uint) error {
	return DB.Model(&model.Peer{}).Where("user_id = ?", userId).Update("user_id", 0).Error
}

// ListByUserIds 根据用户id取列表
func (ps *PeerService) ListByUserIds(userIds []uint, page, pageSize uint) (res *model.PeerList) {
	res = &model.PeerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Peer{})
	tx.Where("user_id in (?)", userIds)
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Peers)
	return
}

func (ps *PeerService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.PeerList) {
	res = &model.PeerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Peer{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Peers)
	return
}

// ListFilterByUserId 根据用户id过滤Peer列表
func (ps *PeerService) ListFilterByUserId(page, pageSize uint, where func(tx *gorm.DB), userId uint) (res *model.PeerList) {
	userWhere := func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
		// 如果还有额外的筛选条件，执行它
		if where != nil {
			where(tx)
		}
	}
	return ps.List(page, pageSize, userWhere)
}

// Create 创建
func (ps *PeerService) Create(u *model.Peer) error {
	if u == nil {
		return errors.New("PeerNotFound")
	}
	if strings.TrimSpace(u.Id) == "" || len(u.Id) > 64 {
		return errors.New("PeerIdRequired")
	}
	if len(u.Uuid) > 128 {
		return errors.New("InvalidPeerUuid")
	}
	// 设备必须归属某个服务端, 未指定时归入默认服务端
	if u.ServerId == 0 {
		u.ServerId = AllService.ServerService.DefaultServerId()
	}
	// 同一设备 id/uuid 的创建串行化, 防止未认证 sysinfo 并发请求绕过查重写入重复设备
	lockKey := "peer_create_" + u.Id
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	if ps.FindById(u.Id, u.ServerId).RowId != 0 {
		return errors.New("PeerExists")
	}
	// uuid 是设备身份凭据, 不允许两个 peer 共用, 否则 SysInfo/心跳/令牌清理都会命中错误设备。
	// 不同设备 id 的并发创建需要额外按 uuid 串行化, 否则两个请求都能通过查重。
	if u.Uuid != "" {
		uuidLock := "peer_uuid_" + u.Uuid
		Lock.Lock(uuidLock)
		defer Lock.UnLock(uuidLock)
		if ps.FindByUuid(u.Uuid, u.ServerId).RowId != 0 {
			return errors.New("PeerUuidExists")
		}
	}
	// 主键由数据库生成, 忽略管理员/客户端提交的 row_id
	u.RowId = 0
	return DB.Create(u).Error
}

// Delete 删除, 同时也应该删除token
// ClearUserId 解除设备与已删除用户的关联(零值不会被 struct Updates 写入)
func (ps *PeerService) ClearUserId(rowId uint) error {
	if rowId == 0 {
		return errors.New("PeerNotFound")
	}
	return DB.Model(&model.Peer{}).Where("row_id = ?", rowId).Update("user_id", 0).Error
}

func (ps *PeerService) Delete(u *model.Peer) error {
	if u == nil || u.RowId == 0 {
		return errors.New("PeerNotFound")
	}
	uuid := u.Uuid
	err := DB.Delete(u).Error
	if err != nil {
		return err
	}
	// 删除token; 空 uuid 不能作为清理条件, 否则会误删所有 web/admin 会话
	if uuid == "" {
		return nil
	}
	return AllService.UserService.FlushTokenByUuid(uuid)
}

// GetUuidListByIDs 根据ids获取uuid列表
func (ps *PeerService) GetUuidListByIDs(ids []uint) ([]string, error) {
	var uuids []string
	err := DB.Model(&model.Peer{}).
		Where("row_id in (?)", ids).
		Pluck("uuid", &uuids).Error
	//过滤uuids中的空字符串
	var newUuids []string
	for _, uuid := range uuids {
		if uuid != "" {
			newUuids = append(newUuids, uuid)
		}
	}
	return newUuids, err
}

// BatchDelete 批量删除, 同时也应该删除token
func (ps *PeerService) BatchDelete(ids []uint) error {
	if len(ids) == 0 || len(ids) > 10000 {
		return errors.New("InvalidIds")
	}
	uuids, err := ps.GetUuidListByIDs(ids)
	if err != nil {
		return err
	}
	err = DB.Where("row_id in (?)", ids).Delete(&model.Peer{}).Error
	if err != nil {
		return err
	}
	// 删除token
	return AllService.UserService.FlushTokenByUuids(uuids)
}

// Update 更新
func (ps *PeerService) Update(u *model.Peer) error {
	if u == nil || u.RowId == 0 {
		return errors.New("PeerNotFound")
	}
	return DB.Model(u).Updates(u).Error
}

// UpdateAdmin 后台编辑设备, 使用 map 更新以便清空 alias、把 group_id 取消为 0
func (ps *PeerService) UpdateAdmin(u *model.Peer) error {
	if u == nil || u.RowId == 0 {
		return errors.New("PeerNotFound")
	}
	if strings.TrimSpace(u.Id) == "" || len(u.Id) > 64 {
		return errors.New("PeerIdRequired")
	}
	if len(u.Uuid) > 128 {
		return errors.New("InvalidPeerUuid")
	}
	old := ps.InfoByRowId(u.RowId)
	if old.RowId == 0 {
		return errors.New("PeerNotFound")
	}
	// 未提交 uuid 时保留原值, 避免后台部分更新把设备身份清空
	if u.Uuid == "" {
		u.Uuid = old.Uuid
	}
	// 设备 id 被地址簿/登录日志引用, 后台修改会产生孤儿记录; 需要变更时请删除后重新登记。
	if u.Id != old.Id {
		return errors.New("PeerIdImmutable")
	}
	if ex := ps.FindById(u.Id, old.ServerId); ex.RowId != 0 && ex.RowId != u.RowId {
		return errors.New("PeerExists")
	}
	if u.Uuid != "" {
		// uuid 是设备身份凭据, 不允许两个设备共用, 否则 SysInfo/心跳无法区分
		uuidLock := "peer_uuid_" + u.Uuid
		Lock.Lock(uuidLock)
		defer Lock.UnLock(uuidLock)
		if ex := ps.FindByUuid(u.Uuid, old.ServerId); ex.RowId != 0 && ex.RowId != u.RowId {
			return errors.New("PeerUuidExists")
		}
	}
	if u.GroupId != 0 && AllService.GroupService.InfoById(u.GroupId).Id == 0 {
		return errors.New("GroupNotFound")
	}
	return DB.Model(&model.Peer{}).Where("row_id = ?", u.RowId).Updates(map[string]interface{}{
		"id":       u.Id,
		"cpu":      u.Cpu,
		"hostname": u.Hostname,
		"memory":   u.Memory,
		"os":       u.Os,
		"username": u.Username,
		"uuid":     u.Uuid,
		"version":  u.Version,
		"group_id": u.GroupId,
		"alias":    u.Alias,
	}).Error
}
