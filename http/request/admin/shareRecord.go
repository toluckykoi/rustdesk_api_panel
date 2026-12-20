package admin

type ShareRecordQuery struct {
	UserId   uint `json:"user_id" form:"user_id"`
	ServerId uint `json:"server_id" form:"server_id"`
	PageQuery
}

type ShareRecordForm struct {
	Id     uint `json:"id" form:"id"`
	UserId uint `json:"user_id" form:"user_id"`
}

type PeerShareRecordBatchDeleteForm struct {
	Ids []uint `json:"ids" validate:"required"`
}
