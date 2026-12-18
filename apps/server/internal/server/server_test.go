package server_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/gorilla/websocket"
	"live-danmu/server/internal/bilibili"
	"live-danmu/server/internal/douyu"
	"live-danmu/server/internal/huya"
	"live-danmu/server/internal/models"
	"live-danmu/server/internal/server"
)

func TestDouyuProtocolAndMapping(t *testing.T) {
	pkt := douyu.EncodePacket("type@=mrkl/")
	if len(pkt) != 4+4+4+len("type@=mrkl/")+1 {
		t.Fatalf("unexpected douyu packet len: %d", len(pkt))
	}
	if binary.LittleEndian.Uint32(pkt[8:12]) != 0x2b1 {
		t.Fatalf("unexpected magic")
	}

	parsed := douyu.ParseSTT("type@=chatmsg/uid@=1001/nn@=张三@A测试/txt@=hello@Sworld/level@=12/bnn@=粉丝/bl@=5/")
	if parsed == nil || parsed["nn"] != "张三@测试" || parsed["txt"] != "hello/world" {
		t.Fatalf("ParseSTT failed: %+v", parsed)
	}

	cl := douyu.NewClient("9999", nil, nil, models.LiveClientCallbacks{})
	msg := cl.MapToDanmuMessage(parsed)
	if msg == nil || msg.Type != models.TypeChat || msg.User.Nickname != "张三@测试" || msg.User.Level != 12 {
		t.Fatalf("douyu chat mapping failed: %+v", msg)
	}

	gift := cl.MapToDanmuMessage(douyu.ParseSTT("type@=dgb/uid@=1002/nn@=老板/gfid@=20000/gfcnt@=2/hits@=5/"))
	if gift == nil || gift.Type != models.TypeGift || gift.Gift.Count != 2 || gift.Gift.Hits != 5 {
		t.Fatalf("douyu gift mapping failed: %+v", gift)
	}
}

func TestBilibiliProtocolZlibBrotliAndProtobuf(t *testing.T) {
	qs := bilibili.SignWbiQuery(map[string]string{"id": "12345", "type": "0"}, "abcdefghijklmnopqrstuvwxyz012345", "6789abcdefghijklmnopqrstuvwxyz01")
	if !strings.Contains(qs, "w_rid=") || !strings.Contains(qs, "id=12345") {
		t.Fatalf("SignWbiQuery failed: %s", qs)
	}

	// 测试 Protobuf INTERACT_WORD_V2 解码 (field 1=uid:123, field 2=uname:"测试", field 5=msgType:1)
	pb := []byte{
		0x08, 123, // field 1 varint 123
		0x12, 6, 0xe6, 0xb5, 0x8b, 0xe8, 0xaf, 0x95, // field 2 string "测试"
		0x28, 1, // field 5 varint 1
	}
	uid, uname, msgType, ok := bilibili.DecodeInteractWordV2(pb)
	if !ok || uid != "123" || uname != "测试" || msgType != 1 {
		t.Fatalf("DecodeInteractWordV2 failed: %s %s %d %v", uid, uname, msgType, ok)
	}

	var received []models.DanmuMessage
	authOK := false
	cl := bilibili.NewClient("12345", models.LiveClientCallbacks{
		OnDanmu: func(m models.DanmuMessage) { received = append(received, m) },
	})

	// 构造内层 DANMU_MSG 与 INTERACT_WORD_V2 包
	chatJSON := `{"cmd":"DANMU_MSG","info":[[0,0,0,0,0,0,0,0,0,0,0,0,0,{"url":"http://img.test/big.png"},0,{"extra":"{\"emots\":{\"[doge]\":{\"url\":\"http://img.test/d.png\"}}}"}],"你好 [doge]",[10001,"B站用户"],[10,"牌子",0,"12345"],[20]]}`
	inner1 := bilibili.EncodePacket(5, []byte(chatJSON))
	v2JSON, _ := json.Marshal(map[string]any{
		"cmd":  "INTERACT_WORD_V2",
		"data": map[string]any{"pb": base64.StdEncoding.EncodeToString(pb)},
	})
	inner2 := bilibili.EncodePacket(5, v2JSON)
	combined := append(inner1, inner2...)

	// 1) op=8 认证成功
	cl.DecodePackets(bilibili.EncodePacket(8, []byte(`{"code":0}`)), func() { authOK = true })
	if !authOK {
		t.Fatalf("expected authOK callback")
	}

	// 2) ver=2 zlib 压缩测试
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(combined)
	_ = zw.Close()
	zPkt := bilibili.EncodePacket(5, zbuf.Bytes())
	binary.BigEndian.PutUint16(zPkt[6:8], 2)
	cl.DecodePackets(zPkt, nil)
	if len(received) != 2 || received[0].Type != models.TypeChat || received[0].BigEmoteURL != "https://img.test/big.png" || received[0].Emotes["[doge]"] != "https://img.test/d.png" {
		t.Fatalf("zlib decode failed: %+v", received)
	}
	if received[1].Type != models.TypeEnter || received[1].User.Nickname != "测试" {
		t.Fatalf("v2 enter decode failed: %+v", received[1])
	}

	// 3) ver=3 brotli 压缩测试
	received = nil
	var bbuf bytes.Buffer
	bw := brotli.NewWriter(&bbuf)
	_, _ = bw.Write(inner1)
	_ = bw.Close()
	bPkt := bilibili.EncodePacket(5, bbuf.Bytes())
	binary.BigEndian.PutUint16(bPkt[6:8], 3)
	cl.DecodePackets(bPkt, nil)
	if len(received) != 1 || received[0].Content != "你好 [doge]" {
		t.Fatalf("brotli decode failed: %+v", received)
	}
}

func TestHuyaJceAndPacketHandling(t *testing.T) {
	// JCE 往返读写测试
	var w huya.JceWriter
	w.WriteInt32(17, 0)
	w.WriteString("hello", 1)
	tags := huya.NewJceReader(w.Bytes()).ReadAllTags()
	if tags[0].(int64) != 17 || tags[1].(string) != "hello" {
		t.Fatalf("JCE roundtrip failed: %+v", tags)
	}

	registered := false
	var received []models.DanmuMessage
	cl := huya.NewClient("8888", models.LiveClientCallbacks{
		OnDanmu: func(m models.DanmuMessage) { received = append(received, m) },
	})

	// cmdType=17 注册响应
	var regResp huya.JceWriter
	regResp.WriteInt32(17, 0)
	cl.HandlePacket(regResp.Bytes(), func() { registered = true })
	if !registered {
		t.Fatalf("expected huya registered callback")
	}

	// 构造礼物推送 (cmdType=7 -> push uri=6501)
	var giftPayload huya.JceWriter
	giftPayload.WriteInt32(4, 0) // 虎粮
	giftPayload.WriteInt32(3, 2) // count=3
	giftPayload.WriteInt32(777, 4)
	giftPayload.WriteString("虎牙大佬", 6)
	giftPayload.WriteInt32(5, 9) // hits=5

	var pushBody huya.JceWriter
	pushBody.WriteInt32(6501, 1)
	pushBody.WriteBytes(giftPayload.Bytes(), 2)

	var top huya.JceWriter
	top.WriteInt32(7, 0)
	top.WriteBytes(pushBody.Bytes(), 1)

	cl.HandlePacket(top.Bytes(), nil)
	if len(received) != 1 || received[0].Type != models.TypeGift || received[0].Gift.Name != "虎粮" || received[0].Gift.Count != 3 || received[0].Gift.Hits != 5 {
		t.Fatalf("huya gift decode failed: %+v", received)
	}
}

func TestHTTPAndWebSocketEndpoints(t *testing.T) {
	tmpDir := t.TempDir()
	distDir := filepath.Join(tmpDir, "apps", "web", "dist")
	_ = os.MkdirAll(distDir, 0o755)
	_ = os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html>live-danmu</html>"), 0o644)

	app := server.NewApp(tmpDir)
	srv := httptest.NewServer(app)
	defer srv.Close()

	// /api/health
	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("/api/health failed: %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()

	// 静态托管
	resp, err = http.Get(srv.URL + "/")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("static / failed: %v", err)
	}
	resp.Body.Close()

	// WebSocket /ws 交互测试
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.Close()

	// ping -> pong
	_ = conn.WriteJSON(map[string]string{"action": "ping"})
	var ev map[string]any
	if err := conn.ReadJSON(&ev); err != nil || ev["event"] != "pong" {
		t.Fatalf("expected pong, got %v %v", ev, err)
	}

	// unsubscribe -> disconnected
	_ = conn.WriteJSON(map[string]string{"action": "unsubscribe"})
	if err := conn.ReadJSON(&ev); err != nil || ev["event"] != "status" || ev["state"] != "disconnected" {
		t.Fatalf("expected disconnected status, got %v %v", ev, err)
	}

	// invalid roomId -> error
	_ = conn.WriteJSON(map[string]string{"action": "subscribe", "platform": "douyu", "roomId": "bad room!"})
	if err := conn.ReadJSON(&ev); err != nil || ev["event"] != "error" {
		t.Fatalf("expected error for bad roomId, got %v %v", ev, err)
	}
}
