package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type AddressBookService struct {
}

func (s *AddressBookService) Info(id string) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("id = ?", id).First(p)
	return p
}

func (s *AddressBookService) InfoByUserIdAndId(userid uint, id string) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("user_id = ? and id = ?", userid, id).First(p)
	return p
}

func (s *AddressBookService) InfoByUserIdAndIdAndCid(userid uint, id string, cid uint) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("user_id = ? and id = ? and collection_id = ?", userid, id, cid).First(p)
	return p
}
func (s *AddressBookService) InfoByRowId(id uint) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("row_id = ?", id).First(p)
	return p
}
func (s *AddressBookService) ListByUserId(userId, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *AddressBookService) ListByUserIds(userIds []uint, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id in (?)", userIds)
	})
	return
}

// AddAddressBook
func (s *AddressBookService) AddAddressBook(ab *model.AddressBook) error {
	if ab == nil {
		return gorm.ErrInvalidValue
	}
	if ab.UserId == 0 {
		return errors.New("UserNotFound")
	}
	if err := validateAddressBook(ab); err != nil {
		return err
	}
	// 主键由数据库生成, 不接受客户端提交 row_id
	ab.RowId = 0
	// 关联对象只能由服务端维护, 防止客户端通过 Create 的关联保存篡改集合
	ab.Collection = nil
	lockKey := fmt.Sprintf("address_book_%d", ab.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	if ab.CollectionId > 0 {
		// 这里只校验集合存在。共享集合的写入权限由调用方(CheckUserWritePrivilege)校验,
		// 否则会把“共享地址簿可写”规则一并挡掉。
		col := s.CollectionInfoById(ab.CollectionId)
		if col == nil || col.Id == 0 {
			return errors.New("InvalidCollection")
		}
	}
	if ex := s.InfoByUserIdAndIdAndCid(ab.UserId, ab.Id, ab.CollectionId); ex.RowId != 0 {
		return errors.New("ItemExists")
	}
	var count int64
	if err := DB.Model(&model.AddressBook{}).
		Where("user_id = ? and collection_id = ?", ab.UserId, ab.CollectionId).
		Count(&count).Error; err != nil {
		return err
	}
	if count >= 10000 {
		return errors.New("TooManyAddressBooks")
	}
	return DB.Create(ab).Error
}

// CanReadPeerInfo 判断 viewer 是否有权读取该设备的元信息(主机名/用户名/系统)。
// 地址簿添加只应自动填充自己可见的设备, 否则可枚举设备 id 拉取任意设备的
// hostname/username 等元数据。
func (s *AddressBookService) CanReadPeerInfo(viewerId uint, peer *model.Peer) bool {
	u := AllService.UserService.InfoById(viewerId)
	return s.CanReadPeerInfoByUser(u, peer)
}

// CanReadPeerInfoByUser 同 CanReadPeerInfo, 但由调用方传入已查询的 viewer,
// 批量地址簿同步时避免每条记录都查一次用户。
func (s *AddressBookService) CanReadPeerInfoByUser(u *model.User, peer *model.Peer) bool {
	if peer == nil || peer.RowId == 0 || u == nil || u.Id == 0 {
		return false
	}
	if AllService.UserService.IsAdmin(u) || peer.UserId == u.Id {
		return true
	}
	if peer.UserId == 0 {
		return false
	}
	owner := AllService.UserService.InfoById(peer.UserId)
	if owner == nil || owner.Id == 0 || owner.GroupId != u.GroupId {
		return false
	}
	// 跨服务端即使同分组也不得互相读取设备元信息
	if AllService.ServerService.UserServerId(u) != AllService.ServerService.UserServerId(owner) {
		return false
	}
	// 共享分组内成员互相可见设备, 与 /api/group/peers 的口径保持一致
	gr := AllService.GroupService.InfoById(u.GroupId)
	return gr != nil && gr.Id != 0 && gr.Type == model.GroupTypeShare
}

// validateAddressBook 校验客户端可提交的地址簿字段长度与标签数据大小
func validateAddressBook(ab *model.AddressBook) error {
	if ab == nil {
		return gorm.ErrInvalidValue
	}
	if ab.Id == "" || len(ab.Id) > 128 || len(ab.Username) > 255 || len(ab.Password) > 255 ||
		len(ab.Hostname) > 255 || len(ab.Alias) > 255 || len(ab.Platform) > 64 ||
		len(ab.Hash) > 512 || len(ab.RdpPort) > 16 || len(ab.RdpUsername) > 255 ||
		len(ab.LoginName) > 255 || len(ab.Note) > 1024 || len(ab.Tags) > 64*1024 {
		return errors.New("InvalidAddressBook")
	}
	return nil
}

// NormalizeTags 校验并规范化标签列表, 供批量导入等入口复用
func NormalizeTags(tags []string) ([]string, error) {
	if len(tags) > 1000 {
		return nil, errors.New("TooManyTags")
	}
	res := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || len([]rune(tag)) > 64 {
			return nil, errors.New("InvalidTagName")
		}
		res = append(res, tag)
	}
	return res, nil
}

// UpdateAddressBook
func (s *AddressBookService) UpdateAddressBook(abs []*model.AddressBook, userId uint) error {
	if userId == 0 {
		return errors.New("UserNotFound")
	}
	// 与 /api/ab 列表上限保持一致, 防止一次请求写入过多记录
	if len(abs) > 10000 {
		return errors.New("TooManyAddressBooks")
	}
	// 同一批数据里不允许出现重复的设备 id, 否则全量同步可能插入重复记录
	seen := make(map[string]struct{}, len(abs))
	for _, ab := range abs {
		if ab == nil {
			return gorm.ErrInvalidValue
		}
		if _, ok := seen[ab.Id]; ok {
			return errors.New("DuplicateAddressBook")
		}
		seen[ab.Id] = struct{}{}
	}
	// 同一用户的地址簿全量同步串行化, 避免并发请求重复插入/误删
	Lock.Lock(fmt.Sprintf("address_book_%d", userId))
	defer Lock.UnLock(fmt.Sprintf("address_book_%d", userId))
	viewer := AllService.UserService.InfoById(userId)
	//比较peers和数据库中的数据，如果peers中的数据在数据库中不存在，则添加，如果存在则更新，如果数据库中的数据在peers中不存在，则删除
	// 注意: /api/ab 只对应默认地址簿(collection_id=0), 必须限定范围,
	// 否则用户拥有的集合地址簿(collection_id>0)会被当作"请求中不存在"而误删
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	//1. 获取数据库中的数据
	var dbABs []*model.AddressBook
	if err := tx.Where("user_id = ? and collection_id = ?", userId, 0).Find(&dbABs).Error; err != nil {
		tx.Rollback()
		return err
	}
	//2. 比较peers和数据库中的数据
	//2.1 获取peers中的id
	aBIds := make(map[string]*model.AddressBook)
	for _, ab := range abs {
		if ab == nil || ab.Id == "" {
			continue
		}
		if err := validateAddressBook(ab); err != nil {
			tx.Rollback()
			return err
		}
		aBIds[ab.Id] = ab
	}
	//2.2 获取数据库中的id
	dbABIds := make(map[string]*model.AddressBook)
	for _, dbAb := range dbABs {
		dbABIds[dbAb.Id] = dbAb
	}
	newCount := 0
	for id := range aBIds {
		if _, ok := dbABIds[id]; !ok {
			newCount++
		}
	}
	if len(dbABIds)+newCount > 10000 {
		tx.Rollback()
		return errors.New("TooManyAddressBooks")
	}
	//2.3 比较peers和数据库中的数据
	for id, ab := range aBIds {
		dbAB, ok := dbABIds[id]
		ab.UserId = userId
		ab.CollectionId = 0
		ab.RowId = 0 // 主键只能由数据库生成, 不接受客户端提交
		ab.Collection = nil
		if !ok {
			//添加
			if ab.Platform == "" || ab.Username == "" || ab.Hostname == "" {
				peer := AllService.PeerService.FindById(ab.Id)
				if AllService.AddressBookService.CanReadPeerInfoByUser(viewer, peer) {
					ab.Platform = AllService.AddressBookService.PlatformFromOs(peer.Os)
					ab.Username = peer.Username
					ab.Hostname = peer.Hostname
				}
			}
			if err := tx.Create(ab).Error; err != nil {
				tx.Rollback()
				return err
			}
		} else {
			//更新: 客户端提交的是完整记录, 需要允许把字段清空(如删除 alias),
			//因此用 Select("*") 全量更新, 同时排除主键/归属/创建时间, 防越权改写
			if err := tx.Model(&model.AddressBook{}).Where("row_id = ?", dbAB.RowId).
				Select("*").Omit("row_id", "user_id", "collection_id", "created_at").
				Updates(ab).Error; err != nil {
				tx.Rollback()
				return err
			}
		}
	}
	//2.4 删除
	for id, dbAB := range dbABIds {
		_, ok := aBIds[id]
		if !ok {
			if err := tx.Delete(dbAB).Error; err != nil {
				tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit().Error
}

func (s *AddressBookService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AddressBookList) {
	res = &model.AddressBookList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AddressBook{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AddressBooks)
	return
}

func (s *AddressBookService) FromPeer(peer *model.Peer) (a *model.AddressBook) {
	a = &model.AddressBook{}
	a.Id = peer.Id
	a.Username = peer.Username
	a.Hostname = peer.Hostname
	a.UserId = peer.UserId
	a.Platform = s.PlatformFromOs(peer.Os)
	return a
}

// Create 创建
func (s *AddressBookService) Create(u *model.AddressBook) error {
	if u == nil {
		return gorm.ErrInvalidValue
	}
	if u.UserId == 0 {
		return errors.New("UserNotFound")
	}
	if err := validateAddressBook(u); err != nil {
		return err
	}
	// 主键由数据库生成, 避免客户端提交 row_id 造成越权覆盖或主键冲突
	u.RowId = 0
	// 关联对象只能由服务端维护, 防止通过 Create 的关联保存篡改集合
	u.Collection = nil
	lockKey := fmt.Sprintf("address_book_%d", u.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	if u.CollectionId > 0 && !s.CheckCollectionOwner(u.UserId, u.CollectionId) {
		return errors.New("InvalidCollection")
	}
	if ex := s.InfoByUserIdAndIdAndCid(u.UserId, u.Id, u.CollectionId); ex.RowId != 0 {
		return errors.New("ItemExists")
	}
	var count int64
	if err := DB.Model(&model.AddressBook{}).
		Where("user_id = ? and collection_id = ?", u.UserId, u.CollectionId).
		Count(&count).Error; err != nil {
		return err
	}
	if count >= 10000 {
		return errors.New("TooManyAddressBooks")
	}
	return DB.Create(u).Error
}
func (s *AddressBookService) Delete(u *model.AddressBook) error {
	if u == nil || u.RowId == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Delete(u).Error
}

// Update 更新
func (s *AddressBookService) Update(u *model.AddressBook) error {
	if u == nil || u.RowId == 0 {
		return gorm.ErrInvalidValue
	}
	u.Collection = nil
	return DB.Model(u).Updates(u).Error
}

// UpdateByMap 更新
func (s *AddressBookService) UpdateByMap(u *model.AddressBook, data map[string]interface{}) error {
	if u == nil || u.RowId == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Model(u).Updates(data).Error
}

// UpdateAll 更新
func (s *AddressBookService) UpdateAll(u *model.AddressBook) error {
	if u == nil || u.RowId == 0 {
		return gorm.ErrInvalidValue
	}
	if err := validateAddressBook(u); err != nil {
		return err
	}
	// 关联对象只能由服务端维护, 防止客户端借全量更新篡改集合
	u.Collection = nil
	return DB.Model(u).Select("*").Omit("created_at", "row_id").Updates(u).Error
}

// ShareByWebClient 分享
func (s *AddressBookService) ShareByWebClient(m *model.ShareRecord) error {
	if m == nil {
		return gorm.ErrInvalidValue
	}
	m.Id = 0
	var count int64
	if err := DB.Model(&model.ShareRecord{}).Where("user_id = ?", m.UserId).Count(&count).Error; err != nil {
		return err
	}
	if count >= 1000 {
		return errors.New("TooManyShareRecords")
	}
	m.ShareToken = uuid.New().String()
	if m.ServerId == 0 {
		if u := AllService.UserService.InfoById(m.UserId); u != nil && u.Id != 0 {
			m.ServerId = AllService.ServerService.UserServerId(u)
		}
	}
	return DB.Create(m).Error
}

// SharedPeer
func (s *AddressBookService) SharedPeer(shareToken string) *model.ShareRecord {
	m := &model.ShareRecord{}
	DB.Where("share_token = ?", shareToken).First(m)
	return m
}

// PlatformFromOs
func (s *AddressBookService) PlatformFromOs(os string) string {
	if strings.Contains(os, "Android") || strings.Contains(os, "android") {
		return "Android"
	}
	if strings.Contains(os, "Windows") || strings.Contains(os, "windows") {
		return "Windows"
	}
	if strings.Contains(os, "Linux") || strings.Contains(os, "linux") {
		return "Linux"
	}
	if strings.Contains(os, "mac") || strings.Contains(os, "Mac") {
		return "Mac OS"
	}
	return ""
}
func (s *AddressBookService) ListByUserIdAndCollectionId(userId, cid, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ? and collection_id = ?", userId, cid)
	})
	return
}
func (s *AddressBookService) ListCollection(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AddressBookCollectionList) {
	res = &model.AddressBookCollectionList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AddressBookCollection{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AddressBookCollection)
	return
}
func (s *AddressBookService) ListCollectionByIds(ids []uint) (res []*model.AddressBookCollection) {
	DB.Where("id in ?", ids).Find(&res)
	return res
}

func (s *AddressBookService) ListCollectionByUserId(userId uint) (res *model.AddressBookCollectionList) {
	res = s.ListCollection(1, 10000, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *AddressBookService) CollectionInfoById(id uint) *model.AddressBookCollection {
	p := &model.AddressBookCollection{}
	DB.Where("id = ?", id).First(p)
	return p
}

func (s *AddressBookService) CollectionReadRules(user *model.User) (res []*model.AddressBookCollectionRule) {
	// 仅允许看到同一服务端内用户分享的集合, 防止跨服务端数据泄露
	isSuper := AllService.ServerService.IsSuperAdmin(user)
	vid := AllService.ServerService.UserServerId(user)
	did := AllService.ServerService.DefaultServerId()
	ownerInServer := "user_id in (select id from users where server_id = ? or (server_id = 0 and is_admin = ? and ? = ?))"
	// personalRules
	var personalRules []*model.AddressBookCollectionRule
	tx2 := DB.Model(&model.AddressBookCollectionRule{})
	tx2.Where("type = ? and to_id = ? and rule > 0", model.ShareAddressBookRuleTypePersonal, user.Id)
	if !isSuper {
		tx2.Where(ownerInServer, vid, true, did, vid)
	}
	tx2.Find(&personalRules)
	res = append(res, personalRules...)

	//group
	var groupRules []*model.AddressBookCollectionRule
	tx3 := DB.Model(&model.AddressBookCollectionRule{})
	tx3.Where("type = ? and to_id = ? and rule > 0", model.ShareAddressBookRuleTypeGroup, user.GroupId)
	if !isSuper {
		tx3.Where(ownerInServer, vid, true, did, vid)
	}
	tx3.Find(&groupRules)
	res = append(res, groupRules...)
	return
}

func (s *AddressBookService) UserMaxRule(user *model.User, uid, cid uint) int {
	if user == nil {
		return 0
	}
	// ismy?
	if user.Id == uid {
		return model.ShareAddressBookRuleRuleFullControl
	}
	// 默认地址簿(collection_id=0)只属于本人, 不参与分享;
	// 历史上可能存在 cid=0 的规则, 这里统一视为无权限。
	if cid == 0 || uid == 0 {
		return 0
	}
	// 跨服务端禁止访问他人地址簿(超级管理员除外)
	if owner := AllService.UserService.InfoById(uid); owner == nil || owner.Id == 0 ||
		(!AllService.ServerService.IsSuperAdmin(user) &&
			AllService.ServerService.UserServerId(owner) != AllService.ServerService.UserServerId(user)) {
		return 0
	}
	max := 0
	personalRules := &model.AddressBookCollectionRule{}
	tx := DB.Model(&model.AddressBookCollectionRule{})
	tx.Where("user_id = ? and type = ? and collection_id = ? and to_id = ?", uid, model.ShareAddressBookRuleTypePersonal, cid, user.Id).First(personalRules)
	if personalRules.Id != 0 {
		max = personalRules.Rule
		if max == model.ShareAddressBookRuleRuleFullControl {
			return max
		}
	}

	groupRules := &model.AddressBookCollectionRule{}
	tx2 := DB.Model(&model.AddressBookCollectionRule{})
	tx2.Where("user_id = ? and type = ? and collection_id = ? and to_id = ?", uid, model.ShareAddressBookRuleTypeGroup, cid, user.GroupId).First(groupRules)
	if groupRules.Id != 0 {
		if groupRules.Rule > max {
			max = groupRules.Rule
		}
		if max == model.ShareAddressBookRuleRuleFullControl {
			return max
		}
	}
	return max
}

func (s *AddressBookService) CheckUserReadPrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleRead
}
func (s *AddressBookService) CheckUserWritePrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleReadWrite
}
func (s *AddressBookService) CheckUserFullControlPrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleFullControl
}

func validateCollectionName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return "", errors.New("InvalidCollectionName")
	}
	return name, nil
}

func (s *AddressBookService) CreateCollection(t *model.AddressBookCollection) error {
	if t == nil {
		return gorm.ErrInvalidValue
	}
	if t.UserId == 0 {
		return errors.New("UserNotFound")
	}
	name, err := validateCollectionName(t.Name)
	if err != nil {
		return err
	}
	t.Name = name
	// 主键由数据库生成, 忽略客户端提交的 id
	t.Id = 0
	var count int64
	if err := DB.Model(&model.AddressBookCollection{}).
		Where("user_id = ?", t.UserId).Count(&count).Error; err != nil {
		return err
	}
	if count >= 1000 {
		return errors.New("TooManyCollections")
	}
	return DB.Create(t).Error
}

func (s *AddressBookService) UpdateCollection(t *model.AddressBookCollection) error {
	if t == nil || t.Id == 0 {
		return gorm.ErrInvalidValue
	}
	name, err := validateCollectionName(t.Name)
	if err != nil {
		return err
	}
	t.Name = name
	// 集合归属用户不可通过更新迁移, 否则地址簿/分享规则会与集合归属不一致
	return DB.Model(t).Select("name").Updates(t).Error
}

func (s *AddressBookService) DeleteCollection(t *model.AddressBookCollection) error {
	if t == nil || t.Id == 0 {
		return gorm.ErrInvalidValue
	}
	// 与 UpdateAddressBook/Create 串行化, 避免删除集合时并发写入地址簿造成孤儿数据
	lockKey := fmt.Sprintf("address_book_%d", t.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	//删除集合下的所有规则、地址簿，再删除集合
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	if err := tx.Where("collection_id = ?", t.Id).Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Where("collection_id = ?", t.Id).Delete(&model.AddressBook{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// 集合下的标签也一并清理, 否则会残留指向已删除集合的孤立标签
	if err := tx.Where("collection_id = ?", t.Id).Delete(&model.Tag{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(t).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

func (s *AddressBookService) RuleInfoById(u uint) *model.AddressBookCollectionRule {
	p := &model.AddressBookCollectionRule{}
	DB.Where("id = ?", u).First(p)
	return p
}
func (s *AddressBookService) RuleInfoByToIdAndCid(t int, toid, cid, uid uint) *model.AddressBookCollectionRule {
	p := &model.AddressBookCollectionRule{}
	// collection_id=0 表示默认地址簿, 不同用户的默认地址簿共用 cid=0,
	// 必须带上 user_id 才能避免把"别的用户已分享"误判成本用户重复分享
	DB.Where("type = ? and to_id = ? and collection_id = ? and user_id = ?", t, toid, cid, uid).First(p)
	return p
}
func (s *AddressBookService) CreateRule(t *model.AddressBookCollectionRule) error {
	if t == nil {
		return gorm.ErrInvalidValue
	}
	if t.UserId == 0 || t.CollectionId == 0 {
		return errors.New("InvalidRule")
	}
	if err := s.validateRuleTarget(t); err != nil {
		return err
	}
	if !s.CheckCollectionOwner(t.UserId, t.CollectionId) {
		return errors.New("InvalidCollection")
	}
	// 主键由数据库生成, 忽略客户端提交的 id
	t.Id = 0
	// 与同一用户的地址簿/集合变更串行化, 防止两个并发请求通过重复校验后写入相同规则
	lockKey := fmt.Sprintf("address_book_%d", t.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	// 服务层兜底去重, 防止两个并发请求都通过控制器校验后写入重复规则
	if ex := s.RuleInfoByToIdAndCid(t.Type, t.ToId, t.CollectionId, t.UserId); ex.Id != 0 {
		return errors.New("RuleExists")
	}
	var count int64
	if err := DB.Model(&model.AddressBookCollectionRule{}).
		Where("user_id = ?", t.UserId).Count(&count).Error; err != nil {
		return err
	}
	if count >= 10000 {
		return errors.New("TooManyRules")
	}
	return DB.Create(t).Error
}

func (s *AddressBookService) ListRules(page uint, size uint, f func(tx *gorm.DB)) *model.AddressBookCollectionRuleList {
	res := &model.AddressBookCollectionRuleList{}
	res.Page = int64(page)
	res.PageSize = int64(size)
	tx := DB.Model(&model.AddressBookCollectionRule{})
	if f != nil {
		f(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, size))
	tx.Find(&res.AddressBookCollectionRule)
	return res
}

func (s *AddressBookService) UpdateRule(t *model.AddressBookCollectionRule) error {
	if t == nil || t.Id == 0 {
		return gorm.ErrInvalidValue
	}
	ex := s.RuleInfoById(t.Id)
	if ex.Id == 0 {
		return errors.New("RuleNotFound")
	}
	// 归属用户固定为规则原所有者, 防止管理员接口把规则迁移给其他用户
	t.UserId = ex.UserId
	if t.CollectionId == 0 || !s.CheckCollectionOwner(t.UserId, t.CollectionId) {
		return errors.New("InvalidCollection")
	}
	if err := s.validateRuleTarget(t); err != nil {
		return err
	}
	// 与该用户的地址簿/集合变更串行化, 防止并发更新把两条规则改成同一目标
	lockKey := fmt.Sprintf("address_book_%d", t.UserId)
	Lock.Lock(lockKey)
	defer Lock.UnLock(lockKey)
	// 更新后也不能与同用户其它规则重复(排除自身)
	if ex := s.RuleInfoByToIdAndCid(t.Type, t.ToId, t.CollectionId, t.UserId); ex.Id != 0 && ex.Id != t.Id {
		return errors.New("RuleExists")
	}
	// 规则只能作用于集合地址簿(默认地址簿不参与分享), 与 CreateRule 保持一致
	return DB.Model(t).Select("collection_id", "rule", "type", "to_id").Updates(t).Error
}

// validateRuleTarget 校验分享规则的类型、权限和目标对象
func (s *AddressBookService) validateRuleTarget(t *model.AddressBookCollectionRule) error {
	if t == nil || t.UserId == 0 || t.ToId == 0 ||
		(t.Type != model.ShareAddressBookRuleTypePersonal && t.Type != model.ShareAddressBookRuleTypeGroup) ||
		t.Rule < model.ShareAddressBookRuleRuleRead || t.Rule > model.ShareAddressBookRuleRuleFullControl {
		return errors.New("InvalidRule")
	}
	if t.Type == model.ShareAddressBookRuleTypePersonal {
		if t.ToId == t.UserId {
			return errors.New("CannotShareToSelf")
		}
		owner := AllService.UserService.InfoById(t.UserId)
		u := AllService.UserService.InfoById(t.ToId)
		if u == nil || u.Id == 0 || owner == nil || owner.Id == 0 {
			return errors.New("InvalidRule")
		}
		if AllService.ServerService.UserServerId(owner) != AllService.ServerService.UserServerId(u) {
			return errors.New("CrossServerNotAllowed")
		}
	} else if g := AllService.GroupService.InfoById(t.ToId); g == nil || g.Id == 0 {
		return errors.New("InvalidRule")
	}
	return nil
}

func (s *AddressBookService) DeleteRule(t *model.AddressBookCollectionRule) error {
	if t == nil || t.Id == 0 {
		return gorm.ErrInvalidValue
	}
	return DB.Delete(t).Error
}

// CheckCollectionOwner 检查Collection的所有者
func (s *AddressBookService) CheckCollectionOwner(uid uint, cid uint) bool {
	if uid == 0 || cid == 0 {
		return false
	}
	p := s.CollectionInfoById(cid)
	return p.Id != 0 && p.UserId == uid
}

func (s *AddressBookService) BatchUpdateTags(abs []*model.AddressBook, tags []string) error {
	if len(abs) == 0 || len(abs) > 10000 || len(tags) > 1000 {
		return errors.New("InvalidParams")
	}
	names := make([]string, 0, len(tags))
	for _, name := range tags {
		name = strings.TrimSpace(name)
		if name == "" || len([]rune(name)) > 64 {
			return errors.New("InvalidTagName")
		}
		names = append(names, name)
	}
	ids := make([]uint, 0, len(abs))
	for _, ab := range abs {
		if ab == nil || ab.RowId == 0 {
			return errors.New("InvalidParams")
		}
		ids = append(ids, ab.RowId)
	}
	tagsv, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return DB.Model(&model.AddressBook{}).Where("row_id in ?", ids).Update("tags", tagsv).Error
}
