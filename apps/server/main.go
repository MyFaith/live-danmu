package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"live-danmu/server/internal/server"
)

func resolveRootDir() string {
	if env := strings.TrimSpace(os.Getenv("LIVE_DANMU_ROOT")); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for i := 0; i < 6; i++ {
			if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
				if fi, err := os.Stat(filepath.Join(dir, "apps")); err == nil && fi.IsDir() {
					return dir
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
		return cwd
	}
	return "."
}

func main() {
	rootDir := resolveRootDir()
	app := server.NewApp(rootDir)
	app.InitBackground()

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Printf("[Server] Go 直播弹幕服务已启动: http://localhost:%s", port)
	log.Printf("[Server] WebSocket 端点: ws://localhost:%s/ws", port)
	if err := http.ListenAndServe(addr, app); err != nil {
		log.Fatalf("[Server] HTTP 服务异常退出: %v", err)
	}
}
