package model

type UserToken struct {
	IdModel
	UserId     uint   `json:"user_id" gorm:"default:0;not null;index"`
	DeviceUuid string `json:"device_uuid" gorm:"default:'';omitempty;"`
	DeviceId   string `json:"device_id" gorm:"default:'';omitempty;"`
	// Token 存储的是 token 的 sha256 摘要(hex), 明文 token 不落库, 防止数据库泄露即会话全失守
	Token     string `json:"token" gorm:"default:'';not null;index"`
	ExpiredAt int64  `json:"expired_at" gorm:"default:0;not null;"`
	TimeModel
}

type UserTokenList struct {
	UserTokens []UserToken `json:"list"`
	Pagination
}
