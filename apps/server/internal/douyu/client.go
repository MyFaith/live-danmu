package douyu

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"live-danmu/server/internal/models"
	"live-danmu/server/internal/services"
)

const (
	douyuAddr            = "danmuproxy.douyu.com:8601"
	heartbeatInterval    = 40 * time.Second
	maxPacketSize        = 1024 * 1024
	maxReconnectAttempts = 5
)

type Client struct {
	roomID string
	gifts  *services.GiftService
	emotes *services.EmoteService
	cb     models.LiveClientCallbacks

	mu        sync.Mutex
	conn      net.Conn
	destroyed bool
	stopCh    chan struct{}
	attempts  int
}

func NewClient(roomID string, gifts *services.GiftService, emotes *services.EmoteService, cb models.LiveClientCallbacks) *Client {
	return &Client{
		roomID: roomID,
		gifts:  gifts,
		emotes: emotes,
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
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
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
			Platform: models.PlatformDouyu,
			RoomID:   c.roomID,
			Message:  msg,
		})
	}
}

func EncodePacket(payload string) []byte {
	pb := []byte(payload)
	bodyLen := 4 + 4 + len(pb) + 1
	pkt := make([]byte, 4+bodyLen)
	binary.LittleEndian.PutUint32(pkt[0:4], uint32(bodyLen))
	binary.LittleEndian.PutUint32(pkt[4:8], uint32(bodyLen))
	binary.LittleEndian.PutUint32(pkt[8:12], 0x000002b1)
	copy(pkt[12:], pb)
	pkt[12+len(pb)] = 0
	return pkt
}

func ParseSTT(raw string) map[string]string {
	if raw == "" {
		return nil
	}
	res := make(map[string]string)
	for _, pair := range strings.Split(raw, "/") {
		if pair == "" {
			continue
		}
		idx := strings.Index(pair, "@=")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(pair[:idx])
		val := strings.ReplaceAll(pair[idx+2:], "@S", "/")
		val = strings.ReplaceAll(val, "@A", "@")
		if key != "" {
			res[key] = val
		}
	}
	if len(res) == 0 {
		return nil
	}
	return res
}

func (c *Client) connectLoop() {
	for !c.isDestroyed() {
		c.emitStatus(models.StateConnecting, fmt.Sprintf("正在连接斗鱼弹幕服务器 (房间 %s)...", c.roomID))
		conn, err := net.DialTimeout("tcp", douyuAddr, 10*time.Second)
		if err != nil {
			if c.isDestroyed() {
				return
			}
			log.Printf("[DouyuClient:%s] Dial error: %v", c.roomID, err)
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
		c.conn = conn
		c.attempts = 0
		c.mu.Unlock()

		_, _ = conn.Write(EncodePacket(fmt.Sprintf("type@=loginreq/roomid@=%s/", c.roomID)))
		_, _ = conn.Write(EncodePacket(fmt.Sprintf("type@=joingroup/rid@=%s/gid@=-9999/", c.roomID)))
		c.emitStatus(models.StateConnected, fmt.Sprintf("已连接到房间 %s", c.roomID))

		hbStop := make(chan struct{})
		go func(cn net.Conn) {
			ticker := time.NewTicker(heartbeatInterval)
			defer ticker.Stop()
			for {
				select {
				case <-hbStop:
					return
				case <-c.stopCh:
					return
				case <-ticker.C:
					_, _ = cn.Write(EncodePacket("type@=mrkl/"))
				}
			}
		}(conn)

		c.readLoop(conn)
		close(hbStop)
		_ = conn.Close()

		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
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

func (c *Client) readLoop(conn net.Conn) {
	var buf []byte
	tmp := make([]byte, 8192)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for len(buf) >= 4 {
				pktLen := int(int32(binary.LittleEndian.Uint32(buf[0:4])))
				if pktLen < 8 || pktLen > maxPacketSize {
					buf = buf[:0]
					break
				}
				if len(buf) < 4+pktLen {
					break
				}
				if 4+pktLen > 12 {
					raw := strings.TrimSuffix(string(buf[12:4+pktLen]), "\x00")
					if body := ParseSTT(raw); body != nil {
						if msg := c.MapToDanmuMessage(body); msg != nil && c.cb.OnDanmu != nil {
							c.cb.OnDanmu(*msg)
						}
					}
				}
				buf = buf[4+pktLen:]
			}
		}
		if err != nil {
			if !c.isDestroyed() {
				log.Printf("[DouyuClient:%s] Read error: %v", c.roomID, err)
			}
			return
		}
	}
}

func (c *Client) MapToDanmuMessage(body map[string]string) *models.DanmuMessage {
	typeMap := map[string]models.DanmuMessageType{
		"chatmsg":     models.TypeChat,
		"dgb":         models.TypeGift,
		"uenter":      models.TypeEnter,
		"ssd":         models.TypeSuperchat,
		"upgrade":     models.TypeRankup,
		"newblackres": models.TypeBan,
		"blab":        models.TypeBadgeup,
	}
	mapped, ok := typeMap[body["type"]]
	if !ok {
		return nil
	}

	level, _ := strconv.Atoi(body["level"])
	badgeLevel, _ := strconv.Atoi(body["bl"])
	nickname := body["nn"]
	if nickname == "" {
		nickname = "匿名用户"
	}
	user := &models.DanmuUser{
		UID:         body["uid"],
		Nickname:    nickname,
		Level:       level,
		BadgeName:   body["bnn"],
		BadgeLevel:  badgeLevel,
		BadgeRoomID: body["brid"],
	}

	msg := &models.DanmuMessage{
		ID:        models.NewUUID(),
		Platform:  models.PlatformDouyu,
		Type:      mapped,
		Timestamp: time.Now().UnixMilli(),
		RoomID:    c.roomID,
		User:      user,
	}

	switch mapped {
	case models.TypeChat:
		msg.Content = body["txt"]
		if c.emotes != nil {
			msg.Emotes = c.emotes.ExtractDouyuEmotes(msg.Content)
		}
	case models.TypeSuperchat:
		msg.Content = body["content"]
		if msg.Content == "" {
			msg.Content = body["txt"]
		}
	case models.TypeGift:
		gfid := body["gfid"]
		hits, _ := strconv.Atoi(body["hits"])
		if hits < 1 {
			hits = 1
		}
		count, _ := strconv.Atoi(body["gfcnt"])
		if count < 1 {
			count = 1
		}
		giftName := fmt.Sprintf("礼物 #%s", gfid)
		if gfid == "" {
			giftName = "礼物 #未知"
		}
		var price float64
		var icon string
		if c.gifts != nil {
			if meta, found := c.gifts.GetGift(gfid); found {
				giftName = meta.Name
				price = meta.Price
				icon = meta.Icon
			}
		}
		msg.Gift = &models.DanmuGift{
			ID:    gfid,
			Name:  giftName,
			Count: count,
			Hits:  hits,
			Price: price,
			Icon:  icon,
		}
	case models.TypeRankup:
		prev := level - 1
		if prev < 0 {
			prev = 0
		}
		msg.Meta = &models.DanmuMeta{PrevLevel: prev, NewLevel: level}
	case models.TypeBadgeup:
		prev, _ := strconv.Atoi(body["lbl"])
		msg.Meta = &models.DanmuMeta{PrevLevel: prev, NewLevel: badgeLevel}
	}

	return msg
}
