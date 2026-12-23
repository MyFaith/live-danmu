package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"live-danmu/server/internal/bilibili"
	"live-danmu/server/internal/douyu"
	"live-danmu/server/internal/huya"
	"live-danmu/server/internal/models"
	"live-danmu/server/internal/services"
)

var (
	reMultiRoom = regexp.MustCompile(`^/api/room/(douyu|bilibili|huya)/([a-zA-Z0-9_-]{1,32})$`)
	reSingleRm  = regexp.MustCompile(`^/api/room/([a-zA-Z0-9_-]{1,32})$`)
	reValidRoom = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)

	staticMimeTypes = map[string]string{
		".html":  "text/html; charset=utf-8",
		".js":    "application/javascript; charset=utf-8",
		".css":   "text/css; charset=utf-8",
		".svg":   "image/svg+xml",
		".png":   "image/png",
		".jpg":   "image/jpeg",
		".jpeg":  "image/jpeg",
		".webp":  "image/webp",
		".woff2": "font/woff2",
		".json":  "application/json; charset=utf-8",
		".ico":   "image/x-icon",
	}

	wsUpgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
)

type App struct {
	gifts      *services.GiftService
	emotes     *services.EmoteService
	webDistDir string
	webFS      fs.FS
	startedAt  time.Time
}

func NewApp(rootDir string) *App {
	return &App{
		gifts:      services.NewGiftService(),
		emotes:     services.NewEmoteService(),
		webDistDir: filepath.Join(rootDir, "apps", "web", "dist"),
		startedAt:  time.Now(),
	}
}

// WithWebFS 使用内嵌的静态页面文件系统（用于单文件可执行程序）。
func (a *App) WithWebFS(fsys fs.FS) *App {
	if fsys != nil {
		if _, err := fs.Stat(fsys, "index.html"); err == nil {
			a.webFS = fsys
		}
	}
	return a
}

func (a *App) InitBackground() {
	go a.gifts.Init()
	go a.emotes.Init()
}

func (a *App) createLiveClient(platform models.LivePlatform, roomID string, cb models.LiveClientCallbacks) models.LiveClient {
	switch platform {
	case models.PlatformBilibili:
		return bilibili.NewClient(roomID, cb)
	case models.PlatformHuya:
		return huya.NewClient(roomID, cb)
	default:
		return douyu.NewClient(roomID, a.gifts, a.emotes, cb)
	}
}

func sendJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (a *App) serveStatic(w http.ResponseWriter, r *http.Request, pathname string) bool {
	if a.webFS != nil && a.serveStaticFromFS(w, r, pathname) {
		return true
	}
	info, err := os.Stat(a.webDistDir)
	if err != nil || !info.IsDir() {
		return false
	}
	rel := pathname
	if rel == "/" {
		rel = "/index.html"
	}
	cleaned := filepath.Clean(strings.TrimPrefix(rel, "/"))
	if strings.HasPrefix(cleaned, "..") {
		cleaned = "index.html"
	}
	target := filepath.Join(a.webDistDir, cleaned)
	if fi, err := os.Stat(target); err != nil || fi.IsDir() {
		target = filepath.Join(a.webDistDir, "index.html")
	}
	if _, err := os.Stat(target); err != nil {
		return false
	}
	ext := strings.ToLower(filepath.Ext(target))
	if ct, ok := staticMimeTypes[ext]; ok {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if ext == ".html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(pathname, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFile(w, r, target)
	return true
}

func (a *App) serveStaticFromFS(w http.ResponseWriter, r *http.Request, pathname string) bool {
	cleaned := strings.TrimPrefix(path.Clean("/"+pathname), "/")
	if cleaned == "" {
		cleaned = "index.html"
	}
	target := cleaned
	info, err := fs.Stat(a.webFS, target)
	if err != nil || info.IsDir() {
		// 对缺失的静态资源直接返回 404，其余路径回退到首页
		if strings.HasPrefix(pathname, "/assets/") {
			return false
		}
		target = "index.html"
		if _, err := fs.Stat(a.webFS, target); err != nil {
			return false
		}
	}
	f, err := a.webFS.Open(target)
	if err != nil {
		return false
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	ext := strings.ToLower(path.Ext(target))
	if ct, ok := staticMimeTypes[ext]; ok {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if ext == ".html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(pathname, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/ws" {
		a.handleWS(w, r)
		return
	}

	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	pathname := r.URL.Path
	if pathname == "/api/health" {
		sendJSON(w, 200, map[string]any{
			"ok":          true,
			"giftsLoaded": a.gifts.GetCount(),
			"uptime":      time.Since(a.startedAt).Seconds(),
		})
		return
	}

	if m := reMultiRoom.FindStringSubmatch(pathname); len(m) == 3 {
		info := services.FetchRoomInfo(r.Context(), models.LivePlatform(m[1]), m[2])
		if info == nil {
			sendJSON(w, 404, map[string]any{"error": "未找到该直播间信息"})
			return
		}
		sendJSON(w, 200, map[string]any{"data": info})
		return
	}

	if m := reSingleRm.FindStringSubmatch(pathname); len(m) == 2 {
		info := services.FetchRoomInfo(r.Context(), models.PlatformDouyu, m[1])
		if info == nil {
			sendJSON(w, 404, map[string]any{"error": "未找到该直播间信息"})
			return
		}
		sendJSON(w, 200, map[string]any{"data": info})
		return
	}

	if a.serveStatic(w, r, pathname) {
		return
	}
	sendJSON(w, 404, map[string]any{"error": "Not Found"})
}

func (a *App) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var writeMu sync.Mutex
	var stateMu sync.Mutex
	var liveClient models.LiveClient
	var activeSessionID int64
	closed := false

	pushEvent := func(payload any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		if closed {
			return
		}
		_ = conn.WriteJSON(payload)
	}

	cleanupClient := func() {
		stateMu.Lock()
		cl := liveClient
		liveClient = nil
		stateMu.Unlock()
		if cl != nil {
			cl.Destroy()
		}
	}

	defer func() {
		stateMu.Lock()
		activeSessionID++
		stateMu.Unlock()
		writeMu.Lock()
		closed = true
		writeMu.Unlock()
		cleanupClient()
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var cmd models.ClientCommand
		if err := json.Unmarshal(raw, &cmd); err != nil {
			pushEvent(map[string]any{"event": "error", "message": "无效的消息格式"})
			continue
		}

		switch cmd.Action {
		case "ping":
			pushEvent(map[string]any{"event": "pong"})
		case "unsubscribe":
			stateMu.Lock()
			activeSessionID++
			stateMu.Unlock()
			cleanupClient()
			pushEvent(map[string]any{
				"event":   "status",
				"state":   models.StateDisconnected,
				"message": "已断开房间连接",
			})
		case "subscribe":
			platform := models.PlatformDouyu
			if cmd.Platform == models.PlatformBilibili || cmd.Platform == models.PlatformHuya {
				platform = cmd.Platform
			}
			inputRoomID := strings.TrimSpace(cmd.RoomID)
			if !reValidRoom.MatchString(inputRoomID) {
				pushEvent(map[string]any{"event": "error", "message": "请输入有效的房间号或英文别名"})
				continue
			}

			stateMu.Lock()
			activeSessionID++
			sessionID := activeSessionID
			stateMu.Unlock()
			cleanupClient()

			pushEvent(map[string]any{
				"event":    "status",
				"state":    models.StateConnecting,
				"platform": platform,
				"roomId":   inputRoomID,
				"message":  "正在解析房间信息...",
			})

			go func(sid int64, plat models.LivePlatform, inp string) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()

				roomInfo := services.FetchRoomInfo(ctx, plat, inp)
				stateMu.Lock()
				if sid != activeSessionID {
					stateMu.Unlock()
					return
				}
				stateMu.Unlock()

				resolvedID := ""
				if roomInfo != nil {
					resolvedID = roomInfo.RoomID
				}
				if resolvedID == "" {
					resolvedID = services.ResolveRoomAlias(ctx, plat, inp)
				}

				stateMu.Lock()
				if sid != activeSessionID {
					stateMu.Unlock()
					return
				}
				stateMu.Unlock()

				if resolvedID == "" {
					errMsg := fmt.Sprintf(`未找到房间 "%s"，请检查平台和房间号/别名是否正确`, inp)
					pushEvent(map[string]any{
						"event":    "status",
						"state":    models.StateError,
						"platform": plat,
						"roomId":   inp,
						"message":  errMsg,
					})
					pushEvent(map[string]any{"event": "error", "message": errMsg})
					return
				}

				if roomInfo != nil {
					pushEvent(map[string]any{"event": "room", "data": roomInfo})
				}

				cl := a.createLiveClient(plat, resolvedID, models.LiveClientCallbacks{
					OnStatus: func(st models.StatusPayload) {
						stateMu.Lock()
						valid := sid == activeSessionID
						stateMu.Unlock()
						if !valid {
							return
						}
						pushEvent(map[string]any{
							"event":    "status",
							"state":    st.State,
							"platform": st.Platform,
							"roomId":   st.RoomID,
							"message":  st.Message,
						})
					},
					OnDanmu: func(dm models.DanmuMessage) {
						stateMu.Lock()
						valid := sid == activeSessionID
						stateMu.Unlock()
						if !valid {
							return
						}
						pushEvent(map[string]any{"event": "danmu", "data": dm})
					},
					OnError: func(msg string) {
						stateMu.Lock()
						valid := sid == activeSessionID
						stateMu.Unlock()
						if !valid {
							return
						}
						pushEvent(map[string]any{"event": "error", "message": msg})
					},
				})

				stateMu.Lock()
				if sid != activeSessionID {
					stateMu.Unlock()
					cl.Destroy()
					return
				}
				liveClient = cl
				stateMu.Unlock()
				cl.Start()
			}(sessionID, platform, inputRoomID)
		}
	}
}
