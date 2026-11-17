package api

import (
	"encoding/json"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"strconv"
)

type AuditConnForm struct {
	Action       string   `json:"action"`
	ConnId       int64    `json:"conn_id"`
	Id           string   `json:"id"`
	Peer         []string `json:"peer"`
	Ip           string   `json:"ip"`
	SessionId    float64  `json:"session_id"`
	Type         int      `json:"type"`
	Uuid         string   `json:"uuid"`
	Nonce        string   `json:"nonce"`
	ConnAuditRef string   `json:"conn_audit_ref"`
	Note         string   `json:"note"`
}

func (a *AuditConnForm) ToAuditConn() *model.AuditConn {
	fp := ""
	fn := ""
	if len(a.Peer) >= 1 {
		fp = a.Peer[0]
		if len(a.Peer) == 2 {
			fn = a.Peer[1]
		}
	}
	ssid := strconv.FormatFloat(a.SessionId, 'f', -1, 64)
	return &model.AuditConn{
		Action:       a.Action,
		ConnId:       a.ConnId,
		PeerId:       a.Id,
		FromPeer:     fp,
		FromName:     fn,
		Ip:           a.Ip,
		SessionId:    ssid,
		Type:         a.Type,
		Uuid:         a.Uuid,
		Nonce:        a.Nonce,
		ConnAuditRef: a.ConnAuditRef,
	}
}

// HasPeer 判断请求里是否携带了 peer 信息(老客户端的无 action 更新会带 peer)
func (a *AuditConnForm) HasPeer() bool {
	return len(a.Peer) >= 1
}

type AuditFileForm struct {
	Id     string `json:"id"`
	Info   string `json:"info"`
	IsFile bool   `json:"is_file"`
	Path   string `json:"path"`
	PeerId string `json:"peer_id"`
	Type   int    `json:"type"`
	Uuid   string `json:"uuid"`
	Nonce  string `json:"nonce"`
}
type AuditFileInfo struct {
	Ip   string `json:"ip"`
	Name string `json:"name"`
	Num  int    `json:"num"`
}

func (a *AuditFileForm) ToAuditFile() *model.AuditFile {
	fi := &AuditFileInfo{}
	err := json.Unmarshal([]byte(a.Info), fi)
	if err != nil {
		global.Logger.Warn("ToAuditFile", err)
	}

	return &model.AuditFile{
		PeerId:   a.Id,
		Info:     a.Info,
		IsFile:   a.IsFile,
		FromPeer: a.PeerId,
		Path:     a.Path,
		Type:     a.Type,
		Uuid:     a.Uuid,
		Nonce:    a.Nonce,
		FromName: fi.Name,
		Ip:       fi.Ip,
		Num:      fi.Num,
	}
}

// AuditNoteForm rustdesk 1.5.x PUT /api/audit (dialog.dart updateAuditNoteByGuid)
type AuditNoteForm struct {
	Guid string `json:"guid"`
	Note string `json:"note"`
}

// AuditAlarmForm rustdesk 1.5.x POST /api/audit/alarm (connection.rs post_alarm_audit)
type AuditAlarmForm struct {
	Id           string `json:"id"`
	Uuid         string `json:"uuid"`
	Typ          int    `json:"typ"`
	Info         string `json:"info"`
	ConnId       int64  `json:"conn_id"`
	Nonce        string `json:"nonce"`
	ConnAuditRef string `json:"conn_audit_ref"`
}

func (a *AuditAlarmForm) ToAuditAlarm() *model.AuditAlarm {
	return &model.AuditAlarm{
		PeerId:       a.Id,
		Uuid:         a.Uuid,
		Typ:          a.Typ,
		Info:         a.Info,
		ConnId:       a.ConnId,
		Nonce:        a.Nonce,
		ConnAuditRef: a.ConnAuditRef,
	}
}
