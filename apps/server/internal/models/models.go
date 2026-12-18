package models

import (
	"crypto/rand"
	"fmt"
)

type LivePlatform string

const (
	PlatformDouyu    LivePlatform = "douyu"
	PlatformBilibili LivePlatform = "bilibili"
	PlatformHuya     LivePlatform = "huya"
)

type DanmuMessageType string

const (
	TypeChat      DanmuMessageType = "chat"
	TypeGift      DanmuMessageType = "gift"
	TypeEnter     DanmuMessageType = "enter"
	TypeRankup    DanmuMessageType = "rankup"
	TypeBan       DanmuMessageType = "ban"
	TypeBadgeup   DanmuMessageType = "badgeup"
	TypeSuperchat DanmuMessageType = "superchat"
	TypeSystem    DanmuMessageType = "system"
)

type ConnectionState string

const (
	StateDisconnected ConnectionState = "disconnected"
	StateConnecting   ConnectionState = "connecting"
	StateConnected    ConnectionState = "connected"
	StateReconnecting ConnectionState = "reconnecting"
	StateError        ConnectionState = "error"
)

type DanmuUser struct {
	UID         string `json:"uid"`
	Nickname    string `json:"nickname"`
	Level       int    `json:"level"`
	BadgeName   string `json:"badgeName,omitempty"`
	BadgeLevel  int    `json:"badgeLevel,omitempty"`
	BadgeRoomID string `json:"badgeRoomId,omitempty"`
}

type DanmuGift struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Count int     `json:"count"`
	Hits  int     `json:"hits"`
	Price float64 `json:"price,omitempty"`
	Icon  string  `json:"icon,omitempty"`
}

type DanmuMeta struct {
	PrevLevel int `json:"prevLevel,omitempty"`
	NewLevel  int `json:"newLevel,omitempty"`
}

type DanmuMessage struct {
	ID          string            `json:"id"`
	Platform    LivePlatform      `json:"platform"`
	Type        DanmuMessageType  `json:"type"`
	Timestamp   int64             `json:"timestamp"`
	RoomID      string            `json:"roomId"`
	User        *DanmuUser        `json:"user,omitempty"`
	Content     string            `json:"content,omitempty"`
	Emotes      map[string]string `json:"emotes,omitempty"`
	BigEmoteURL string            `json:"bigEmoteUrl,omitempty"`
	Gift        *DanmuGift        `json:"gift,omitempty"`
	Meta        *DanmuMeta        `json:"meta,omitempty"`
}

type RoomInfo struct {
	Platform  LivePlatform `json:"platform"`
	RoomID    string       `json:"roomId"`
	RoomName  string       `json:"roomName"`
	OwnerName string       `json:"ownerName"`
	Avatar    string       `json:"avatar,omitempty"`
	RoomThumb string       `json:"roomThumb,omitempty"`
	IsLive    bool         `json:"isLive"`
	Hot       *int64       `json:"hot,omitempty"`
	CateName  string       `json:"cateName,omitempty"`
}

type StatusPayload struct {
	State    ConnectionState `json:"state"`
	Platform LivePlatform    `json:"platform,omitempty"`
	RoomID   string          `json:"roomId,omitempty"`
	Message  string          `json:"message,omitempty"`
}

type ClientCommand struct {
	Action   string       `json:"action"`
	Platform LivePlatform `json:"platform,omitempty"`
	RoomID   string       `json:"roomId,omitempty"`
}

type LiveClientCallbacks struct {
	OnStatus func(StatusPayload)
	OnDanmu  func(DanmuMessage)
	OnError  func(string)
}

type LiveClient interface {
	Start()
	Destroy()
}

func NewUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
