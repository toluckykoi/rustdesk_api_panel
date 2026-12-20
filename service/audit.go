package service

import (
	"github.com/google/uuid"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type AuditService struct {
}

func (as *AuditService) AuditConnList(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AuditConnList) {
	res = &model.AuditConnList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AuditConn{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AuditConns)
	return
}

// Create 创建。rustdesk 客户端在传输失败/5xx 时会携带同一个 nonce 重试,
// 这里按 nonce 去重保证幂等;同时为每条记录生成 guid,供 1.5.x 的
// conn/active + PUT /api/audit 备注流程使用。
func (as *AuditService) CreateAuditConn(u *model.AuditConn) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	if u.Nonce != "" {
		// nonce 无唯一索引, 并发下查重存在竞态, 用进程内锁串行化同一 nonce 的写入
		Lock.Lock("audit_nonce_" + u.Nonce)
		defer Lock.UnLock("audit_nonce_" + u.Nonce)
		ex := &model.AuditConn{}
		if DB.Where("nonce = ?", u.Nonce).First(ex).Error == nil && ex.Id != 0 {
			*u = *ex
			return nil
		}
	}
	u.Guid = uuid.NewString()
	res := DB.Create(u).Error
	return res
}
func (as *AuditService) DeleteAuditConn(u *model.AuditConn) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Delete(u).Error
}

// Update 更新
func (as *AuditService) UpdateAuditConn(u *model.AuditConn) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Model(u).Updates(u).Error
}

// InfoByPeerIdAndConnId
func (as *AuditService) InfoByPeerIdAndConnId(peerId string, connId int64, serverId ...uint) (res *model.AuditConn) {
	res = &model.AuditConn{}
	tx := DB.Where("peer_id = ? and conn_id = ?", peerId, connId)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	tx.Order("id desc").First(res)
	return
}

// FindActiveByPeerIdAndSessionId 查找未关闭的连接审计记录(1.5.x conn/active 使用)
func (as *AuditService) FindActiveByPeerIdAndSessionId(peerId, sessionId string, serverId ...uint) (res *model.AuditConn) {
	res = &model.AuditConn{}
	tx := DB.Where("peer_id = ? and session_id = ? and close_time = 0", peerId, sessionId)
	if len(serverId) > 0 && serverId[0] > 0 {
		tx = tx.Where("server_id = ?", serverId[0])
	}
	tx.Order("id desc").First(res)
	return
}

// InfoByGuid 按 guid 查找连接审计记录
func (as *AuditService) InfoByGuid(guid string) *model.AuditConn {
	res := &model.AuditConn{}
	if guid == "" {
		return res
	}
	DB.Where("guid = ?", guid).First(res)
	return res
}

// UpdateNoteByGuid 按 guid 更新会话备注(1.5.x PUT /api/audit)
func (as *AuditService) UpdateNoteByGuid(guid, note string) error {
	if guid == "" {
		return nil
	}
	return DB.Model(&model.AuditConn{}).Where("guid = ?", guid).Update("note", note).Error
}

// UpdateNoteByPeerIdAndSessionId 按 peer+session 更新最新一条记录的备注
func (as *AuditService) UpdateNoteByPeerIdAndSessionId(peerId, sessionId, note string, serverId ...uint) error {
	ex := as.FindActiveByPeerIdAndSessionId(peerId, sessionId, serverId...)
	if ex.Id == 0 {
		// 会话可能已关闭, 退化为按 peer+session 取最新一条
		ex = &model.AuditConn{}
		tx := DB.Where("peer_id = ? and session_id = ?", peerId, sessionId)
		if len(serverId) > 0 && serverId[0] > 0 {
			tx = tx.Where("server_id = ?", serverId[0])
		}
		tx.Order("id desc").First(ex)
	}
	if ex.Id == 0 {
		return nil
	}
	return DB.Model(&model.AuditConn{}).Where("id = ?", ex.Id).Update("note", note).Error
}

// ConnInfoById
func (as *AuditService) ConnInfoById(id uint) (res *model.AuditConn) {
	res = &model.AuditConn{}
	DB.Where("id = ?", id).First(res)
	return
}

// FileInfoById
func (as *AuditService) FileInfoById(id uint) (res *model.AuditFile) {
	res = &model.AuditFile{}
	DB.Where("id = ?", id).First(res)
	return
}

func (as *AuditService) AuditFileList(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AuditFileList) {
	res = &model.AuditFileList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AuditFile{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AuditFiles)
	return
}

// CreateAuditFile
func (as *AuditService) CreateAuditFile(u *model.AuditFile) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	if u.Nonce != "" {
		Lock.Lock("audit_nonce_" + u.Nonce)
		defer Lock.UnLock("audit_nonce_" + u.Nonce)
		ex := &model.AuditFile{}
		if DB.Where("nonce = ?", u.Nonce).First(ex).Error == nil && ex.Id != 0 {
			return nil
		}
	}
	res := DB.Create(u).Error
	return res
}
func (as *AuditService) DeleteAuditFile(u *model.AuditFile) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Delete(u).Error
}

// Update 更新
func (as *AuditService) UpdateAuditFile(u *model.AuditFile) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Model(u).Updates(u).Error
}

func (as *AuditService) BatchDeleteAuditConn(ids []uint) error {
	return DB.Where("id in (?)", ids).Delete(&model.AuditConn{}).Error
}

func (as *AuditService) BatchDeleteAuditFile(ids []uint) error {
	return DB.Where("id in (?)", ids).Delete(&model.AuditFile{}).Error
}

// CreateAuditAlarm
func (as *AuditService) CreateAuditAlarm(u *model.AuditAlarm) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	if u.Nonce != "" {
		Lock.Lock("audit_nonce_" + u.Nonce)
		defer Lock.UnLock("audit_nonce_" + u.Nonce)
		ex := &model.AuditAlarm{}
		if DB.Where("nonce = ?", u.Nonce).First(ex).Error == nil && ex.Id != 0 {
			return nil
		}
	}
	res := DB.Create(u).Error
	return res
}

func (as *AuditService) AuditAlarmList(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AuditAlarmList) {
	res = &model.AuditAlarmList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AuditAlarm{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AuditAlarms)
	return
}

func (as *AuditService) DeleteAuditAlarm(u *model.AuditAlarm) error {
	return DB.Delete(u).Error
}

func (as *AuditService) AlarmInfoById(id uint) (res *model.AuditAlarm) {
	res = &model.AuditAlarm{}
	DB.Where("id = ?", id).First(res)
	return
}

func (as *AuditService) BatchDeleteAuditAlarm(ids []uint) error {
	return DB.Where("id in (?)", ids).Delete(&model.AuditAlarm{}).Error
}
