package model

type ShareRecord struct {
	IdModel
	UserId       uint   `json:"user_id" gorm:"default:0;not null;index"`
	ServerId     uint   `json:"server_id" gorm:"default:0;not null;index"`
	PeerId       string `json:"peer_id" gorm:"default:'';not null;index"`
	ShareToken   string `json:"share_token" gorm:"default:'';not null;index"`
	PasswordType string `json:"password_type" gorm:"default:'';not null;"`
	// Password 存储的是 sha256(明文密码+salt) 摘要的 base64(32字节), 不是明文;
	// json:"-" 确保列表接口不回显该字段
	Password string `json:"-" gorm:"default:'';not null;"`
	Expire   int64  `json:"expire" gorm:"default:0;not null;"`
	TimeModel
}

// ShareRecordList 分享记录列表
type ShareRecordList struct {
	ShareRecords []*ShareRecord `json:"list,omitempty"`
	Pagination
}
