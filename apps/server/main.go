package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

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

type launchOptions struct {
	port     string
	autoOpen bool
}

func parseBoolEnv(key string, fallback bool) bool {
	val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch val {
	case "":
		return fallback
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func parseLaunchOptions(args []string) launchOptions {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	autoOpen := parseBoolEnv("AUTO_OPEN", true)

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--no-open":
			autoOpen = false
		case arg == "--open":
			autoOpen = true
		case strings.HasPrefix(arg, "--port="):
			if v := strings.TrimSpace(strings.TrimPrefix(arg, "--port=")); v != "" {
				port = v
			}
		case arg == "--port" && i+1 < len(args):
			i++
			if v := strings.TrimSpace(args[i]); v != "" {
				port = v
			}
		}
	}

	return launchOptions{port: port, autoOpen: autoOpen}
}

func getLanIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []string
	seen := make(map[string]struct{})
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			s := ip4.String()
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			ips = append(ips, s)
		}
	}
	return ips
}

func shouldAutoOpen(opts launchOptions) bool {
	if !opts.autoOpen {
		return false
	}
	if parseBoolEnv("CI", false) {
		return false
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return false
	}
	if runtime.GOOS == "linux" {
		if strings.TrimSpace(os.Getenv("DISPLAY")) == "" && strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) == "" {
			return false
		}
	}
	return true
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func validatePort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n <= 65535
}

func main() {
	opts := parseLaunchOptions(os.Args[1:])
	if !validatePort(opts.port) {
		fmt.Fprintf(os.Stderr, "启动失败：端口号 \"%s\" 无效，请填写 1 到 65535 之间的数字。\n", opts.port)
		os.Exit(1)
	}

	rootDir := resolveRootDir()
	app := server.NewApp(rootDir).WithWebFS(getEmbeddedWebFS())
	app.InitBackground()

	addr := ":" + opts.port
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "address already in use") ||
			strings.Contains(strings.ToLower(err.Error()), "only one usage of each socket address") {
			fmt.Fprintf(os.Stderr, "启动失败：端口 %s 已被其他程序占用，请先关闭占用程序，或改用其他端口启动（例如 PORT=8090）。\n", opts.port)
		} else {
			fmt.Fprintf(os.Stderr, "启动失败：无法启动服务（%v）。\n", err)
		}
		os.Exit(1)
	}

	localURL := fmt.Sprintf("http://127.0.0.1:%s", opts.port)
	fmt.Println("直播弹幕助手已启动，请用浏览器访问：")
	fmt.Printf("  本机访问：%s\n", localURL)
	lanIPs := getLanIPs()
	for _, ip := range lanIPs {
		fmt.Printf("  局域网访问：http://%s:%s\n", ip, opts.port)
	}
	if len(lanIPs) > 0 {
		fmt.Println("同一网络下的手机或电脑也可以使用局域网地址访问。")
	}
	fmt.Println("关闭这个窗口或按 Ctrl+C 即可停止服务。")

	if shouldAutoOpen(opts) {
		go func() {
			time.Sleep(250 * time.Millisecond)
			openBrowser(localURL)
		}()
	}

	httpServer := &http.Server{Handler: app}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\n正在关闭服务…")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("服务异常退出：%v", err)
	}
}
