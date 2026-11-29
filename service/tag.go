package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

const maxTagsPerUserCollection = 1000

type TagService struct {
}

func (s *TagService) Info(id uint) *model.Tag {
	p := &model.Tag{}
	DB.Where("id = ?", id).First(p)
	return p
}
func (s *TagService) InfoByUserIdAndNameAndCollectionId(userid uint, name string, cid uint) *model.Tag {
	p := &model.Tag{}
	DB.Where("user_id = ? and name = ? and collection_id = ?", userid, name, cid).First(p)
	return p
}

func (s *TagService) ListByUserId(userId uint) (res *model.TagList) {
	res = s.List(1, 1000, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *TagService) ListByUserIdAndCollectionId(userId, cid uint) (res *model.TagList) {
	res = s.List(1, 1000, func(tx *gorm.DB) {
		tx.Where("user_id = ? and collection_id = ?", userId, cid)
		tx.Order("name asc")
	})
	return
}
func (s *TagService) UpdateTags(userId uint, tags map[string]uint) error {
	if userId == 0 {
		return errors.New("UserNotFound")
	}
	if len(tags) > 10000 {
		return errors.New("TooManyTags")
	}
	// 先规范化名称, 避免 " tag " 与 "tag" 被当成两个标签
	normalized := make(map[string]uint, len(tags))
	for name, color := range tags {
		name = strings.TrimSpace(name)
		if name == "" || len([]rune(name)) > 64 {
			return errors.New("InvalidTagName")
		}
		normalized[name] = color
	}
	tags = normalized
	// 与地址簿同步一样按用户串行化, 避免并发下重复创建同名标签
	Lock.Lock(fmt.Sprintf("tags_%d", userId))
	defer Lock.UnLock(fmt.Sprintf("tags_%d", userId))
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	//先查询默认地址簿(collection_id=0)下的 tag
	// 注意: /api/ab 只提交默认地址簿的 tagColors, 不能影响集合地址簿的 tag,
	// 因此这里必须限定 collection_id=0
	var allTags []*model.Tag
	if err := tx.Where("user_id = ? and collection_id = ?", userId, 0).Find(&allTags).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 全量同步同样受单用户标签数量上限约束, 否则可通过一次请求创建海量标签
	existing := make(map[string]bool, len(allTags))
	for _, t := range allTags {
		existing[t.Name] = true
	}
	newCount := 0
	for name := range tags {
		if !existing[name] {
			newCount++
		}
	}
	if len(allTags)+newCount > maxTagsPerUserCollection {
		tx.Rollback()
		return errors.New("TooManyTags")
	}
	for _, t := range allTags {
		if _, ok := tags[t.Name]; !ok {
			//删除
			if err := tx.Delete(t).Error; err != nil {
				tx.Rollback()
				return err
			}
		} else {
			if tags[t.Name] != t.Color {
				//更新
				t.Color = tags[t.Name]
				if err := tx.Save(t).Error; err != nil {
					tx.Rollback()
					return err
				}
			}
			//移除
			delete(tags, t.Name)
		}
	}
	//新增
	for tag, color := range tags {
		t := &model.Tag{}
		t.Name = tag
		t.Color = color
		t.UserId = userId
		t.CollectionId = 0
		if err := tx.Create(t).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}

// InfoById 根据用户id取用户信息
func (s *TagService) InfoById(id uint) *model.Tag {
	u := &model.Tag{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (s *TagService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.TagList) {
	res = &model.TagList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Tag{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Tags)
	return
}

// Create 创建
func (s *TagService) Create(u *model.Tag) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	if u.UserId == 0 {
		return errors.New("UserNotFound")
	}
	// 主键由数据库生成, 忽略客户端提交的 id
	u.Id = 0
	// 名称规范化并限制长度, 管理后台/客户端都不能写入超长或空白标签
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" || len([]rune(u.Name)) > 64 {
		return errors.New("InvalidTagName")
	}
	// 关联集合只能由服务端维护, 防止客户端通过关联保存篡改集合
	u.Collection = nil
	lockKey := fmt.Sprintf("tags_%d", u.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	if ex := s.InfoByUserIdAndNameAndCollectionId(u.UserId, u.Name, u.CollectionId); ex != nil && ex.Id != 0 {
		return errors.New("TagExists")
	}
	var count int64
	if err := DB.Model(&model.Tag{}).
		Where("user_id = ? and collection_id = ?", u.UserId, u.CollectionId).
		Count(&count).Error; err != nil {
		return err
	}
	if count >= maxTagsPerUserCollection {
		return errors.New("TooManyTags")
	}
	return DB.Create(u).Error
}
func (s *TagService) Delete(u *model.Tag) error {
	if u == nil || u.Id == 0 {
		return errors.New("TagNotFound")
	}
	return DB.Delete(u).Error
}

// Update 更新
func (s *TagService) Update(u *model.Tag) error {
	if u == nil || u.Id == 0 {
		return errors.New("TagNotFound")
	}
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" || len([]rune(u.Name)) > 64 {
		return errors.New("InvalidTagName")
	}
	// 归属用户/集合只能由创建时确定, 更新接口不允许迁移标签
	return DB.Model(u).Select("name", "color").Updates(u).Error
}
