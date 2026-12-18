package huya

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"live-danmu/server/internal/models"
)

const (
	huyaWSURL            = "wss://cdnws.api.huya.com"
	heartbeatInterval    = 55 * time.Second
	maxReconnectAttempts = 5
)

var huyaGiftFallback = map[string]string{
	"4":     "虎粮",
	"10":    "小星星",
	"20269": "粉丝荧光棒",
	"20271": "点赞",
	"20273": "宝剑",
	"20275": "魔法书",
	"20277": "荧光棒",
	"20699": "超粉虎粮",
}

var huyaHTTP = &http.Client{Timeout: 6 * time.Second}

type channelInfo struct {
	channelID    string
	subChannelID string
}

func fetchHuyaChannelInfo(ctx context.Context, roomID string) *channelInfo {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://mp.huya.com/cache.php?m=Live&do=profileRoom&roomid="+roomID, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := huyaHTTP.Do(req)
	if err != nil {
		log.Printf("[HuyaClient:%s] 获取频道信息失败: %v", roomID, err)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Status int `json:"status"`
		Data   *struct {
			ProfileInfo *struct {
				YYID int64 `json:"yyid"`
			} `json:"profileInfo"`
			LiveData *struct {
				Channel     int64 `json:"channel"`
				LiveChannel int64 `json:"liveChannel"`
			} `json:"liveData"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &parsed) != nil || parsed.Status != 200 || parsed.Data == nil {
		return nil
	}
	var ch, sub int64
	if parsed.Data.LiveData != nil {
		ch = parsed.Data.LiveData.Channel
		sub = parsed.Data.LiveData.LiveChannel
		if ch == 0 {
			ch = sub
		}
	}
	if ch == 0 && parsed.Data.ProfileInfo != nil {
		ch = parsed.Data.ProfileInfo.YYID
	}
	if ch == 0 {
		return nil
	}
	if sub == 0 {
		sub = ch
	}
	return &channelInfo{
		channelID:    strconv.FormatInt(ch, 10),
		subChannelID: strconv.FormatInt(sub, 10),
	}
}

type Client struct {
	roomID string
	cb     models.LiveClientCallbacks

	mu        sync.Mutex
	ws        *websocket.Conn
	writeMu   sync.Mutex
	destroyed bool
	stopCh    chan struct{}
	attempts  int
}

func NewClient(roomID string, cb models.LiveClientCallbacks) *Client {
	return &Client{
		roomID: roomID,
		cb:     cb,
		stopCh: make(chan struct{}),
	}
}

func (c *Client) Start() {
	go c.connectLoop()
}

func (c *Client) Destroy() {
	c.mu.Lock()
	if c.destroyed {
		c.mu.Unlock()
		return
	}
	c.destroyed = true
	close(c.stopCh)
	if c.ws != nil {
		_ = c.ws.Close()
		c.ws = nil
	}
	c.mu.Unlock()
	c.emitStatus(models.StateDisconnected, "已停止接收弹幕")
}

func (c *Client) isDestroyed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.destroyed
}

func (c *Client) emitStatus(state models.ConnectionState, msg string) {
	if c.cb.OnStatus != nil {
		c.cb.OnStatus(models.StatusPayload{
			State:    state,
			Platform: models.PlatformHuya,
			RoomID:   c.roomID,
			Message:  msg,
		})
	}
}

func (c *Client) writeBinary(conn *websocket.Conn, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return conn.WriteMessage(websocket.BinaryMessage, data)
}

func (c *Client) connectLoop() {
	for !c.isDestroyed() {
		c.emitStatus(models.StateConnecting, fmt.Sprintf("正在连接虎牙弹幕服务器 (房间 %s)...", c.roomID))
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		chInfo := fetchHuyaChannelInfo(ctx, c.roomID)
		cancel()
		if c.isDestroyed() {
			return
		}
		if chInfo == nil {
			c.emitStatus(models.StateError, fmt.Sprintf("未找到虎牙房间 %s，请确认房间号是否正确", c.roomID))
			return
		}

		hdr := http.Header{
			"User-Agent": {"Mozilla/5.0"},
			"Origin":     {"https://www.huya.com"},
		}
		conn, _, err := websocket.DefaultDialer.Dial(huyaWSURL, hdr)
		if err != nil {
			if c.isDestroyed() {
				return
			}
			log.Printf("[HuyaClient:%s] WS dial error: %v", c.roomID, err)
			if c.cb.OnError != nil {
				c.cb.OnError("弹幕连接异常: " + err.Error())
			}
			if !c.waitReconnect() {
				return
			}
			continue
		}

		c.mu.Lock()
		if c.destroyed {
			c.mu.Unlock()
			_ = conn.Close()
			return
		}
		c.ws = conn
		c.mu.Unlock()

		var reg JceWriter
		reg.WriteStringList([]string{"live:" + chInfo.channelID, "chat:" + chInfo.subChannelID}, 0)
		reg.WriteString("", 1)

		var cmd JceWriter
		cmd.WriteInt32(16, 0)
		cmd.WriteBytes(reg.Bytes(), 1)
		_ = c.writeBinary(conn, cmd.Bytes())

		hbStop := make(chan struct{})
		hbStarted := false
		startHB := func() {
			if hbStarted {
				return
			}
			hbStarted = true
			go func(cn *websocket.Conn) {
				ticker := time.NewTicker(heartbeatInterval)
				defer ticker.Stop()
				for {
					select {
					case <-hbStop:
						return
					case <-c.stopCh:
						return
					case <-ticker.C:
						var hb JceWriter
						hb.WriteInt32(18, 0)
						_ = c.writeBinary(cn, hb.Bytes())
					}
				}
			}(conn)
		}

		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				if !c.isDestroyed() {
					log.Printf("[HuyaClient:%s] WS read error: %v", c.roomID, err)
				}
				break
			}
			c.HandlePacket(data, func() {
				c.mu.Lock()
				c.attempts = 0
				c.mu.Unlock()
				startHB()
				c.emitStatus(models.StateConnected, fmt.Sprintf("已连接到虎牙房间 %s", c.roomID))
			})
		}

		close(hbStop)
		_ = conn.Close()
		c.mu.Lock()
		if c.ws == conn {
			c.ws = nil
		}
		c.mu.Unlock()

		if c.isDestroyed() {
			return
		}
		if !c.waitReconnect() {
			return
		}
	}
}

func (c *Client) waitReconnect() bool {
	c.mu.Lock()
	if c.attempts >= maxReconnectAttempts {
		c.mu.Unlock()
		c.emitStatus(models.StateError, "弹幕连接已断开，重连次数已达上限，请手动重新连接")
		return false
	}
	c.attempts++
	att := c.attempts
	c.mu.Unlock()

	delaySec := int(math.Min(math.Pow(2, float64(att-1)), 15))
	c.emitStatus(models.StateReconnecting, fmt.Sprintf("连接已断开，%d 秒后进行第 %d 次重连...", delaySec, att))
	select {
	case <-c.stopCh:
		return false
	case <-time.After(time.Duration(delaySec) * time.Second):
		return !c.isDestroyed()
	}
}

func jceInt(m map[int]any, tag int) (int64, bool) {
	v, ok := m[tag].(int64)
	return v, ok
}

func jceStr(m map[int]any, tag int) string {
	v, _ := m[tag].(string)
	return v
}

func jceBytes(m map[int]any, tag int) []byte {
	v, _ := m[tag].([]byte)
	return v
}

func jceMap(m map[int]any, tag int) map[int]any {
	v, _ := m[tag].(map[int]any)
	return v
}

func (c *Client) HandlePacket(buf []byte, onRegistered func()) {
	top := NewJceReader(buf).ReadAllTags()
	cmdType, ok := jceInt(top, 0)
	if !ok {
		return
	}
	if cmdType == 17 {
		if onRegistered != nil {
			onRegistered()
		}
		return
	}
	if cmdType == 7 {
		inner := jceBytes(top, 1)
		if len(inner) == 0 {
			return
		}
		push := NewJceReader(inner).ReadAllTags()
		uri, _ := jceInt(push, 1)
		payload := jceBytes(push, 2)
		if len(payload) == 0 {
			return
		}
		switch uri {
		case 1400:
			c.handleMessageNotice(payload)
		case 6501:
			c.handleGiftNotice(payload)
		case 6110:
			c.handleEnterNotice(payload)
		}
	}
}

func (c *Client) handleMessageNotice(payload []byte) {
	notice := NewJceReader(payload).ReadAllTags()
	content := jceStr(notice, 3)
	if content == "" {
		return
	}
	sender := jceMap(notice, 0)
	nick := jceStr(sender, 2)
	if nick == "" {
		nick = "匿名用户"
	}
	uid := ""
	if v, ok := jceInt(sender, 0); ok {
		uid = strconv.FormatInt(v, 10)
	}
	if c.cb.OnDanmu != nil {
		c.cb.OnDanmu(models.DanmuMessage{
			ID:        models.NewUUID(),
			Platform:  models.PlatformHuya,
			Type:      models.TypeChat,
			Timestamp: time.Now().UnixMilli(),
			RoomID:    c.roomID,
			User:      &models.DanmuUser{UID: uid, Nickname: nick},
			Content:   content,
		})
	}
}

func (c *Client) handleGiftNotice(payload []byte) {
	gift := NewJceReader(payload).ReadAllTags()
	itemID := ""
	if v, ok := jceInt(gift, 0); ok {
		itemID = strconv.FormatInt(v, 10)
	}
	count := 1
	if v, ok := jceInt(gift, 2); ok && v > 0 {
		count = int(v)
	}
	uid := ""
	if v, ok := jceInt(gift, 4); ok {
		uid = strconv.FormatInt(v, 10)
	}
	nick := jceStr(gift, 6)
	if nick == "" {
		nick = "匿名用户"
	}
	hits := 1
	if v, ok := jceInt(gift, 9); ok && v > 1 {
		hits = int(v)
	}
	giftName := jceStr(gift, 20)
	if giftName == "" {
		giftName = jceStr(gift, 15)
	}
	if giftName == "" {
		giftName = huyaGiftFallback[itemID]
	}
	if giftName == "" {
		if itemID == "" {
			giftName = "礼物 #未知"
		} else {
			giftName = "礼物 #" + itemID
		}
	}
	if c.cb.OnDanmu != nil {
		c.cb.OnDanmu(models.DanmuMessage{
			ID:        models.NewUUID(),
			Platform:  models.PlatformHuya,
			Type:      models.TypeGift,
			Timestamp: time.Now().UnixMilli(),
			RoomID:    c.roomID,
			User:      &models.DanmuUser{UID: uid, Nickname: nick},
			Gift: &models.DanmuGift{
				ID:    itemID,
				Name:  giftName,
				Count: count,
				Hits:  hits,
			},
		})
	}
}

func (c *Client) handleEnterNotice(payload []byte) {
	enter := NewJceReader(payload).ReadAllTags()
	nick := jceStr(enter, 1)
	if nick == "" {
		return
	}
	uid := ""
	if v, ok := jceInt(enter, 0); ok {
		uid = strconv.FormatInt(v, 10)
	}
	noble := jceMap(enter, 3)
	nobleName := jceStr(noble, 3)
	badgeLvl := 0
	if nobleName != "" {
		badgeLvl = 1
	}
	if c.cb.OnDanmu != nil {
		c.cb.OnDanmu(models.DanmuMessage{
			ID:        models.NewUUID(),
			Platform:  models.PlatformHuya,
			Type:      models.TypeEnter,
			Timestamp: time.Now().UnixMilli(),
			RoomID:    c.roomID,
			User: &models.DanmuUser{
				UID:        uid,
				Nickname:   nick,
				BadgeName:  nobleName,
				BadgeLevel: badgeLvl,
			},
		})
	}
}
