package services

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const douyuEmoteURL = "https://msg.douyu.com/wbapi/web/emotion"

var reDouyuEmoteToken = regexp.MustCompile(`\[[^\[\]\s]{1,24}\]`)

type EmoteService struct {
	mu           sync.RWMutex
	douyuEmotes  map[string]string
	lastFetchAt  time.Time
	refreshing   bool
	ttl          time.Duration
	httpClient   *http.Client
}

func NewEmoteService() *EmoteService {
	return &EmoteService{
		douyuEmotes: make(map[string]string),
		ttl:         time.Hour,
		httpClient:  &http.Client{Timeout: 8 * time.Second},
	}
}

func (e *EmoteService) Init() {
	e.RefreshDouyu()
}

func (e *EmoteService) RefreshDouyu() {
	e.mu.Lock()
	if e.refreshing {
		e.mu.Unlock()
		return
	}
	e.refreshing = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.refreshing = false
		e.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, douyuEmoteURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://www.douyu.com/")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		log.Printf("[EmoteService] 拉取斗鱼表情配置失败: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}
	var parsed struct {
		Emotion []struct {
			EM map[string]struct {
				SimpleName string `json:"simple_name"`
				ImgURL     string `json:"img_url"`
			} `json:"em"`
		} `json:"emotion"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return
	}

	wrapBracket := func(s string) string {
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			return s
		}
		return "[" + s + "]"
	}

	next := make(map[string]string)
	for _, pkg := range parsed.Emotion {
		for key, item := range pkg.EM {
			if item.ImgURL == "" {
				continue
			}
			u := strings.Replace(item.ImgURL, "http:", "https:", 1)
			next[wrapBracket(key)] = u
			if item.SimpleName != "" {
				next[wrapBracket(item.SimpleName)] = u
			}
		}
	}
	if len(next) > 0 {
		e.mu.Lock()
		e.douyuEmotes = next
		e.lastFetchAt = time.Now()
		e.mu.Unlock()
		log.Printf("[EmoteService] 已加载 %d 个斗鱼官方表情", len(next))
	}
}

func (e *EmoteService) ExtractDouyuEmotes(content string) map[string]string {
	if content == "" {
		return nil
	}
	matches := reDouyuEmoteToken.FindAllString(content, -1)
	if len(matches) == 0 {
		return nil
	}
	e.mu.RLock()
	needRefresh := time.Since(e.lastFetchAt) > e.ttl
	found := make(map[string]string)
	for _, token := range matches {
		if u, ok := e.douyuEmotes[token]; ok {
			found[token] = u
		}
	}
	e.mu.RUnlock()

	if needRefresh {
		go e.RefreshDouyu()
	}
	if len(found) == 0 {
		return nil
	}
	return found
}
