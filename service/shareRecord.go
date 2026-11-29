package service

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type ShareRecordService struct {
}

// InfoById 根据用户id取用户信息
func (srs *ShareRecordService) InfoById(id uint) *model.ShareRecord {
	u := &model.ShareRecord{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (srs *ShareRecordService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.ShareRecordList) {
	res = &model.ShareRecordList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.ShareRecord{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.ShareRecords)
	return
}

// Create 创建
func (srs *ShareRecordService) Create(u *model.ShareRecord) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	u.Id = 0
	return DB.Create(u).Error
}
func (srs *ShareRecordService) Delete(u *model.ShareRecord) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrRecordNotFound
	}
	return DB.Delete(u).Error
}

// Update 更新
func (srs *ShareRecordService) Update(u *model.ShareRecord) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Model(u).Updates(u).Error
}

// ConsumeOnce 原子消费一次性分享记录, 返回是否由本次请求成功消费
func (srs *ShareRecordService) ConsumeOnce(id uint) (bool, error) {
	res := DB.Where("id = ? and password_type = ?", id, "once").Delete(&model.ShareRecord{})
	return res.RowsAffected > 0, res.Error
}

func (srs *ShareRecordService) BatchDelete(ids []uint) error {
	return DB.Where("id in (?)", ids).Delete(&model.ShareRecord{}).Error
}
