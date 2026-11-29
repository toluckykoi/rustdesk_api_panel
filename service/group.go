package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type GroupService struct {
}

// InfoById 根据用户id取用户信息
func (us *GroupService) InfoById(id uint) *model.Group {
	u := &model.Group{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (us *GroupService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.GroupList) {
	res = &model.GroupList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Group{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Groups)
	return
}

// Create 创建
func (us *GroupService) Create(u *model.Group) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	name, err := validateGroupName(u.Name)
	if err != nil {
		return err
	}
	u.Name = name
	u.Id = 0
	return DB.Create(u).Error
}
func (us *GroupService) Delete(u *model.Group) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	// 服务层兜底: 默认分组不能删, 组内仍有用户时也不能删, 否则用户 group_id 会悬空
	if u.Id == 1 {
		return errors.New("DefaultGroupCannotDelete")
	}
	if len(AllService.UserService.ListIdAndNameByGroupId(u.Id)) > 0 {
		return errors.New("GroupHasUsers")
	}
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	// 清理以该群组为分享对象的地址簿规则, 避免遗留指向不存在群组的规则
	if err := tx.Where("type = ? and to_id = ?", model.ShareAddressBookRuleTypeGroup, u.Id).
		Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(u).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

// Update 更新
func (us *GroupService) Update(u *model.Group) error {
	if u == nil || u.Id == 0 || us.InfoById(u.Id).Id == 0 {
		return gorm.ErrRecordNotFound
	}
	name, err := validateGroupName(u.Name)
	if err != nil {
		return err
	}
	u.Name = name
	return DB.Model(u).Updates(u).Error
}

func validateGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return "", errors.New("InvalidGroupName")
	}
	return name, nil
}

// DeviceGroupInfoById 根据用户id取用户信息
func (us *GroupService) DeviceGroupInfoById(id uint) *model.DeviceGroup {
	u := &model.DeviceGroup{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (us *GroupService) DeviceGroupList(page, pageSize uint, where func(tx *gorm.DB)) (res *model.DeviceGroupList) {
	res = &model.DeviceGroupList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.DeviceGroup{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.DeviceGroups)
	return
}

func (us *GroupService) DeviceGroupCreate(u *model.DeviceGroup) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	name, err := validateGroupName(u.Name)
	if err != nil {
		return err
	}
	u.Name = name
	u.Id = 0
	return DB.Create(u).Error
}
func (us *GroupService) DeviceGroupDelete(u *model.DeviceGroup) error {
	if u == nil || u.Id == 0 {
		return gorm.ErrInvalidValue
	}
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	// 设备组删除后把设备归回默认组, 避免 peer.group_id 指向不存在的组
	if err := tx.Model(&model.Peer{}).Where("group_id = ?", u.Id).Update("group_id", 0).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(u).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

func (us *GroupService) DeviceGroupUpdate(u *model.DeviceGroup) error {
	if u == nil || u.Id == 0 || us.DeviceGroupInfoById(u.Id).Id == 0 {
		return gorm.ErrRecordNotFound
	}
	name, err := validateGroupName(u.Name)
	if err != nil {
		return err
	}
	u.Name = name
	return DB.Model(u).Updates(u).Error
}
