package admin

import "github.com/lejianwen/rustdesk-api/v2/model"

type PeerForm struct {
	RowId    uint   `json:"row_id" `
	ServerId uint   `json:"server_id"`
	Id       string `json:"id" validate:"required,lte=64"`
	Cpu      string `json:"cpu" validate:"omitempty,lte=255"`
	Hostname string `json:"hostname" validate:"omitempty,lte=255"`
	Memory   string `json:"memory" validate:"omitempty,lte=64"`
	Os       string `json:"os" validate:"omitempty,lte=64"`
	Username string `json:"username" validate:"omitempty,lte=255"`
	Uuid     string `json:"uuid" validate:"omitempty,lte=128"`
	Version  string `json:"version" validate:"omitempty,lte=64"`
	GroupId  uint   `json:"group_id"`
	Alias    string `json:"alias" validate:"omitempty,lte=255"`
}

type PeerBatchDeleteForm struct {
	RowIds []uint `json:"row_ids" validate:"required"`
}

// ToPeer
func (f *PeerForm) ToPeer() *model.Peer {
	return &model.Peer{
		RowId:    f.RowId,
		ServerId: f.ServerId,
		Id:       f.Id,
		Cpu:      f.Cpu,
		Hostname: f.Hostname,
		Memory:   f.Memory,
		Os:       f.Os,
		Username: f.Username,
		Uuid:     f.Uuid,
		Version:  f.Version,
		GroupId:  f.GroupId,
		Alias:    f.Alias,
	}
}

type PeerQuery struct {
	PageQuery
	ServerId uint   `json:"server_id" form:"server_id"`
	TimeAgo  int    `json:"time_ago" form:"time_ago"`
	Id       string `json:"id" form:"id"`
	Hostname string `json:"hostname" form:"hostname"`
	Uuids    string `json:"uuids" form:"uuids"`
	Ip       string `json:"ip" form:"ip"`
	Username string `json:"username" form:"username"`
	Alias    string `json:"alias" form:"alias"`
}

type SimpleDataQuery struct {
	Ids []string `json:"ids" form:"ids"`
}
