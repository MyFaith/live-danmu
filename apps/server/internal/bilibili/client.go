package bilibili

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/gorilla/websocket"
	"live-danmu/server/internal/models"
)

const (
	heartbeatInterval    = 30 * time.Second
	maxReconnectAttempts = 5
	defaultHost          = "broadcastlv.chat.bilibili.com"
	defaultPort          = 443
)

var mixinEncTab = []int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28,
	14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54,
	21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52,
}

var (
	reWbiFilter   = regexp.MustCompile(`[!'()*]`)
	reEntryEffect = regexp.MustCompile(`<%(.*?)%>`)
	biliHTTP      = &http.Client{Timeout: 6 * time.Second}

	wbiMu    sync.Mutex
	wbiCache *wbiContext
)

type wbiContext struct {
	buvid     string
	cookie    string
	imgKey    string
	subKey    string
	fetchedAt time.Time
}

func getWbiContext(ctx context.Context) *wbiContext {
	wbiMu.Lock()
	if wbiCache != nil && time.Since(wbiCache.fetchedAt) < 10*time.Minute {
		c := wbiCache
		wbiMu.Unlock()
		return c
	}
	wbiMu.Unlock()

	doGet := func(targetURL, cookie string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := biliHTTP.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	}

	spiRaw, err := doGet("https://api.bilibili.com/x/frontend/finger/spi", "")
	if err != nil {
		return nil
	}
	var spi struct {
		Data struct {
			B3 string `json:"b_3"`
		} `json:"data"`
	}
	_ = json.Unmarshal(spiRaw, &spi)
	buvid := spi.Data.B3
	cookie := ""
	if buvid != "" {
		cookie = "buvid3=" + buvid
	}

	navRaw, err := doGet("https://api.bilibili.com/x/web-interface/nav", cookie)
	if err != nil {
		return nil
	}
	var nav struct {
		Data struct {
			WbiImg struct {
				ImgURL string `json:"img_url"`
				SubURL string `json:"sub_url"`
			} `json:"wbi_img"`
		} `json:"data"`
	}
	_ = json.Unmarshal(navRaw, &nav)
	imgURL := nav.Data.WbiImg.ImgURL
	subURL := nav.Data.WbiImg.SubURL
	if imgURL == "" || subURL == "" {
		return nil
	}

	extractKey := func(u string) string {
		slash := strings.LastIndexByte(u, '/')
		dot := strings.LastIndexByte(u, '.')
		if slash >= 0 && dot > slash {
			return u[slash+1 : dot]
		}
		return ""
	}

	c := &wbiContext{
		buvid:     buvid,
		cookie:    cookie,
		imgKey:    extractKey(imgURL),
		subKey:    extractKey(subURL),
		fetchedAt: time.Now(),
	}
	wbiMu.Lock()
	wbiCache = c
	wbiMu.Unlock()
	return c
}

func SignWbiQuery(params map[string]string, imgKey, subKey string) string {
	raw := imgKey + subKey
	var sb strings.Builder
	for _, n := range mixinEncTab {
		if n < len(raw) {
			sb.WriteByte(raw[n])
		}
		if sb.Len() == 32 {
			break
		}
	}
	mixinKey := sb.String()

	full := make(map[string]string, len(params)+1)
	for k, v := range params {
		full[k] = v
	}
	full["wts"] = strconv.FormatInt(time.Now().Unix(), 10)

	keys := make([]string, 0, len(full))
	for k := range full {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := reWbiFilter.ReplaceAllString(full[k], "")
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
	}
	query := strings.Join(parts, "&")
	sum := md5.Sum([]byte(query + mixinKey))
	return query + "&w_rid=" + hex.EncodeToString(sum[:])
}

type danmuServerInfo struct {
	host  string
	port  int
	token string
	buvid string
}

func fetchDanmuServer(ctx context.Context, roomID int64) danmuServerInfo {
	wbi := getWbiContext(ctx)
	if wbi == nil {
		return danmuServerInfo{host: defaultHost, port: defaultPort}
	}
	qs := SignWbiQuery(map[string]string{
		"id":   strconv.FormatInt(roomID, 10),
		"type": "0",
	}, wbi.imgKey, wbi.subKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?"+qs, nil)
	if err == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set("Cookie", wbi.cookie)
		req.Header.Set("Referer", fmt.Sprintf("https://live.bilibili.com/%d", roomID))
		if resp, err := biliHTTP.Do(req); err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var parsed struct {
				Code int `json:"code"`
				Data struct {
					Token    string `json:"token"`
					HostList []struct {
						Host    string `json:"host"`
						WssPort int    `json:"wss_port"`
					} `json:"host_list"`
				} `json:"data"`
			}
			if json.Unmarshal(body, &parsed) == nil && parsed.Code == 0 && parsed.Data.Token != "" {
				host := defaultHost
				port := defaultPort
				if len(parsed.Data.HostList) > 0 {
					if parsed.Data.HostList[0].Host != "" {
						host = parsed.Data.HostList[0].Host
					}
					if parsed.Data.HostList[0].WssPort > 0 {
						port = parsed.Data.HostList[0].WssPort
					}
				}
				return danmuServerInfo{host: host, port: port, token: parsed.Data.Token, buvid: wbi.buvid}
			}
		}
	}
	return danmuServerInfo{host: defaultHost, port: defaultPort, buvid: wbi.buvid}
}

type Client struct {
	roomID        string
	numericRoomID int64
	cb            models.LiveClientCallbacks

	mu        sync.Mutex
	ws        *websocket.Conn
	writeMu   sync.Mutex
	destroyed bool
	stopCh    chan struct{}
	attempts  int
}

func NewClient(roomID string, cb models.LiveClientCallbacks) *Client {
	num, _ := strconv.ParseInt(roomID, 10, 64)
	return &Client{
		roomID:        roomID,
		numericRoomID: num,
		cb:            cb,
		stopCh:        make(chan struct{}),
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
			Platform: models.PlatformBilibili,
			RoomID:   c.roomID,
			Message:  msg,
		})
	}
}

func EncodePacket(op uint32, body []byte) []byte {
	pkt := make([]byte, 16+len(body))
	binary.BigEndian.PutUint32(pkt[0:4], uint32(16+len(body)))
	binary.BigEndian.PutUint16(pkt[4:6], 16)
	binary.BigEndian.PutUint16(pkt[6:8], 1)
	binary.BigEndian.PutUint32(pkt[8:12], op)
	binary.BigEndian.PutUint32(pkt[12:16], 1)
	copy(pkt[16:], body)
	return pkt
}

func (c *Client) writeBinary(conn *websocket.Conn, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return conn.WriteMessage(websocket.BinaryMessage, data)
}

func (c *Client) connectLoop() {
	for !c.isDestroyed() {
		c.emitStatus(models.StateConnecting, fmt.Sprintf("正在连接 B站 弹幕服务器 (房间 %s)...", c.roomID))
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		info := fetchDanmuServer(ctx, c.numericRoomID)
		cancel()
		if c.isDestroyed() {
			return
		}

		wsURL := fmt.Sprintf("wss://%s:%d/sub", info.host, info.port)
		hdr := http.Header{
			"User-Agent": {"Mozilla/5.0"},
			"Origin":     {"https://live.bilibili.com"},
		}
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
		if err != nil {
			if c.isDestroyed() {
				return
			}
			log.Printf("[BilibiliClient:%s] WS dial error: %v", c.roomID, err)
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

		authBody, _ := json.Marshal(map[string]any{
			"uid":      0,
			"roomid":   c.numericRoomID,
			"protover": 3,
			"buvid":    info.buvid,
			"platform": "web",
			"type":     2,
			"key":      info.token,
		})
		_ = c.writeBinary(conn, EncodePacket(7, authBody))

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
						_ = c.writeBinary(cn, EncodePacket(2, []byte("[object Object]")))
					}
				}
			}(conn)
		}

		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				if !c.isDestroyed() {
					log.Printf("[BilibiliClient:%s] WS read error: %v", c.roomID, err)
				}
				break
			}
			c.DecodePackets(data, func() {
				c.mu.Lock()
				c.attempts = 0
				c.mu.Unlock()
				startHB()
				c.emitStatus(models.StateConnected, fmt.Sprintf("已连接到 B站 房间 %s", c.roomID))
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

func (c *Client) DecodePackets(buf []byte, onAuthOK func()) {
	offset := 0
	for offset+16 <= len(buf) {
		pktLen := int(binary.BigEndian.Uint32(buf[offset : offset+4]))
		hdrLen := int(binary.BigEndian.Uint16(buf[offset+4 : offset+6]))
		ver := binary.BigEndian.Uint16(buf[offset+6 : offset+8])
		op := binary.BigEndian.Uint32(buf[offset+8 : offset+12])

		if pktLen < 16 || offset+pktLen > len(buf) || hdrLen > pktLen {
			break
		}
		body := buf[offset+hdrLen : offset+pktLen]

		if op == 8 {
			if onAuthOK != nil {
				onAuthOK()
			}
		} else if op == 5 {
			switch ver {
			case 2:
				if zr, err := zlib.NewReader(bytes.NewReader(body)); err == nil {
					if dec, err := io.ReadAll(zr); err == nil {
						c.DecodePackets(dec, onAuthOK)
					}
					_ = zr.Close()
				}
			case 3:
				if dec, err := io.ReadAll(brotli.NewReader(bytes.NewReader(body))); err == nil {
					c.DecodePackets(dec, onAuthOK)
				}
			default:
				var payload map[string]any
				if json.Unmarshal(body, &payload) == nil {
					cmd, _ := payload["cmd"].(string)
					if msg := c.MapCommandToDanmu(cmd, payload); msg != nil && c.cb.OnDanmu != nil {
						c.cb.OnDanmu(*msg)
					}
				}
			}
		}
		offset += pktLen
	}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}

func (c *Client) MapCommandToDanmu(cmd string, payload map[string]any) *models.DanmuMessage {
	baseID := models.NewUUID()
	now := time.Now().UnixMilli()

	if strings.HasPrefix(cmd, "DANMU_MSG") {
		info, ok := payload["info"].([]any)
		if !ok || len(info) < 5 {
			return nil
		}
		metaArr, _ := info[0].([]any)
		content := asString(info[1])
		userArr, _ := info[2].([]any)
		badgeArr, _ := info[3].([]any)
		levelArr, _ := info[4].([]any)

		bigEmoteURL := ""
		if len(metaArr) > 13 {
			if em, ok := metaArr[13].(map[string]any); ok {
				if u, ok := em["url"].(string); ok && u != "" {
					bigEmoteURL = strings.Replace(u, "http:", "https:", 1)
				}
			}
		}

		var emotes map[string]string
		if len(metaArr) > 15 {
			if ec, ok := metaArr[15].(map[string]any); ok {
				if extraStr, ok := ec["extra"].(string); ok && extraStr != "" {
					var parsedExtra struct {
						Emots map[string]struct {
							URL string `json:"url"`
						} `json:"emots"`
					}
					if json.Unmarshal([]byte(extraStr), &parsedExtra) == nil && len(parsedExtra.Emots) > 0 {
						m := make(map[string]string)
						for k, v := range parsedExtra.Emots {
							if v.URL != "" {
								m[k] = strings.Replace(v.URL, "http:", "https:", 1)
							}
						}
						if len(m) > 0 {
							emotes = m
						}
					}
				}
			}
		}

		uid, nick := "", "匿名用户"
		if len(userArr) > 0 {
			uid = asString(userArr[0])
		}
		if len(userArr) > 1 && asString(userArr[1]) != "" {
			nick = asString(userArr[1])
		}
		lvl := 0
		if len(levelArr) > 0 {
			lvl = asInt(levelArr[0])
		}
		bName, bRoom := "", ""
		bLvl := 0
		if len(badgeArr) > 0 {
			bLvl = asInt(badgeArr[0])
		}
		if len(badgeArr) > 1 {
			bName = asString(badgeArr[1])
		}
		if len(badgeArr) > 3 {
			bRoom = asString(badgeArr[3])
		}

		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeChat,
			Timestamp: now,
			RoomID:    c.roomID,
			User: &models.DanmuUser{
				UID:         uid,
				Nickname:    nick,
				Level:       lvl,
				BadgeName:   bName,
				BadgeLevel:  bLvl,
				BadgeRoomID: bRoom,
			},
			Content:     content,
			Emotes:      emotes,
			BigEmoteURL: bigEmoteURL,
		}
	}

	if cmd == "SEND_GIFT" {
		data, ok := payload["data"].(map[string]any)
		if !ok {
			return nil
		}
		medal, _ := data["medal_info"].(map[string]any)
		nick := asString(data["uname"])
		if nick == "" {
			nick = "匿名用户"
		}
		gName := asString(data["giftName"])
		if gName == "" {
			gName = "礼物"
		}
		cnt := asInt(data["num"])
		if cnt < 1 {
			cnt = 1
		}
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeGift,
			Timestamp: now,
			RoomID:    c.roomID,
			User: &models.DanmuUser{
				UID:        asString(data["uid"]),
				Nickname:   nick,
				BadgeName:  asString(medal["medal_name"]),
				BadgeLevel: asInt(medal["medal_level"]),
			},
			Gift: &models.DanmuGift{
				ID:    asString(data["giftId"]),
				Name:  gName,
				Count: cnt,
				Hits:  1,
				Price: float64(asInt(data["price"])),
			},
		}
	}

	if cmd == "INTERACT_WORD" {
		data, ok := payload["data"].(map[string]any)
		if !ok || asInt(data["msg_type"]) != 1 {
			return nil
		}
		medal, _ := data["fans_medal"].(map[string]any)
		nick := asString(data["uname"])
		if nick == "" {
			nick = "匿名用户"
		}
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeEnter,
			Timestamp: now,
			RoomID:    c.roomID,
			User: &models.DanmuUser{
				UID:        asString(data["uid"]),
				Nickname:   nick,
				BadgeName:  asString(medal["medal_name"]),
				BadgeLevel: asInt(medal["medal_level"]),
			},
		}
	}

	if cmd == "INTERACT_WORD_V2" {
		data, ok := payload["data"].(map[string]any)
		if !ok {
			return nil
		}
		pbB64, _ := data["pb"].(string)
		if pbB64 == "" {
			return nil
		}
		raw, err := base64.StdEncoding.DecodeString(pbB64)
		if err != nil {
			return nil
		}
		uid, uname, msgType, ok := DecodeInteractWordV2(raw)
		if !ok || msgType != 1 || uname == "" {
			return nil
		}
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeEnter,
			Timestamp: now,
			RoomID:    c.roomID,
			User:      &models.DanmuUser{UID: uid, Nickname: uname},
		}
	}

	if cmd == "ENTRY_EFFECT" {
		data, ok := payload["data"].(map[string]any)
		if !ok {
			return nil
		}
		uinfo, _ := data["uinfo"].(map[string]any)
		base, _ := uinfo["base"].(map[string]any)
		nick := strings.TrimSpace(asString(base["name"]))
		if nick == "" {
			if m := reEntryEffect.FindStringSubmatch(asString(data["copy_writing"])); len(m) > 1 {
				nick = strings.TrimSpace(m[1])
			}
		}
		if nick == "" {
			return nil
		}
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeEnter,
			Timestamp: now,
			RoomID:    c.roomID,
			User:      &models.DanmuUser{UID: asString(data["uid"]), Nickname: nick},
		}
	}

	if cmd == "SUPER_CHAT_MESSAGE" {
		data, ok := payload["data"].(map[string]any)
		if !ok {
			return nil
		}
		userInfo, _ := data["user_info"].(map[string]any)
		medal, _ := data["medal_info"].(map[string]any)
		nick := asString(userInfo["uname"])
		if nick == "" {
			nick = "匿名用户"
		}
		price := asInt(data["price"])
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeSuperchat,
			Timestamp: now,
			RoomID:    c.roomID,
			User: &models.DanmuUser{
				UID:        asString(data["uid"]),
				Nickname:   nick,
				Level:      asInt(userInfo["user_level"]),
				BadgeName:  asString(medal["medal_name"]),
				BadgeLevel: asInt(medal["medal_level"]),
			},
			Content: fmt.Sprintf("[醒目留言 ¥%d] %s", price, asString(data["message"])),
		}
	}

	if cmd == "ROOM_BLOCK_MSG" {
		data, ok := payload["data"].(map[string]any)
		if !ok {
			return nil
		}
		nick := asString(data["uname"])
		if nick == "" {
			nick = "匿名用户"
		}
		return &models.DanmuMessage{
			ID:        baseID,
			Platform:  models.PlatformBilibili,
			Type:      models.TypeBan,
			Timestamp: now,
			RoomID:    c.roomID,
			User:      &models.DanmuUser{UID: asString(data["uid"]), Nickname: nick},
		}
	}

	return nil
}

func DecodeInteractWordV2(buf []byte) (string, string, int, bool) {
	pos := 0
	var uid, uname string
	msgType := 0

	readVarint := func() (uint64, bool) {
		var res uint64
		var shift uint
		for pos < len(buf) && shift < 64 {
			b := buf[pos]
			pos++
			res |= uint64(b&0x7f) << shift
			if b&0x80 == 0 {
				return res, true
			}
			shift += 7
		}
		return 0, false
	}

	for pos < len(buf) {
		key, ok := readVarint()
		if !ok {
			return "", "", 0, false
		}
		fieldNum := key >> 3
		wireType := key & 0x07
		switch wireType {
		case 0:
			val, ok := readVarint()
			if !ok {
				return "", "", 0, false
			}
			if fieldNum == 1 {
				uid = strconv.FormatUint(val, 10)
			} else if fieldNum == 5 {
				msgType = int(val)
			}
		case 2:
			l, ok := readVarint()
			if !ok || pos+int(l) > len(buf) {
				return uid, uname, msgType, true
			}
			if fieldNum == 2 {
				uname = string(buf[pos : pos+int(l)])
			}
			pos += int(l)
		case 1:
			pos += 8
		case 5:
			pos += 4
		default:
			return uid, uname, msgType, true
		}
	}
	return uid, uname, msgType, true
}
