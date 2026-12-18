package services

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const giftConfigURL = "https://webconf.douyucdn.cn/resource/common/prop_gift_list/prop_gift_config.json"

type GiftMeta struct {
	ID    string
	Name  string
	Price float64
	Icon  string
}

type GiftService struct {
	mu          sync.RWMutex
	giftMap     map[string]GiftMeta
	lastFetchAt time.Time
	refreshing  bool
	ttl         time.Duration
	httpClient  *http.Client
}

func NewGiftService() *GiftService {
	return &GiftService{
		giftMap:    make(map[string]GiftMeta),
		ttl:        time.Hour,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}
}

func (g *GiftService) Init() {
	g.Refresh()
}

func (g *GiftService) Refresh() {
	g.mu.Lock()
	if g.refreshing {
		g.mu.Unlock()
		return
	}
	g.refreshing = true
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.refreshing = false
		g.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, giftConfigURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := g.httpClient.Do(req)
	if err != nil {
		log.Printf("[GiftService] 拉取礼物配置失败: %v", err)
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
	text := string(raw)
	start := strings.IndexByte(text, '(')
	end := strings.LastIndexByte(text, ')')
	if start == -1 || end == -1 || end <= start {
		return
	}

	var parsed struct {
		Error int `json:"error"`
		Data  map[string]struct {
			Name string  `json:"name"`
			PC   float64 `json:"pc"`
			HImg string  `json:"himg"`
			BImg string  `json:"bimg"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(text[start+1:end]), &parsed); err != nil || parsed.Error != 0 || len(parsed.Data) == 0 {
		return
	}

	next := make(map[string]GiftMeta, len(parsed.Data))
	for id, info := range parsed.Data {
		if info.Name == "" {
			continue
		}
		icon := info.HImg
		if icon == "" {
			icon = info.BImg
		}
		next[id] = GiftMeta{
			ID:    id,
			Name:  info.Name,
			Price: info.PC,
			Icon:  icon,
		}
	}
	if len(next) > 0 {
		g.mu.Lock()
		g.giftMap = next
		g.lastFetchAt = time.Now()
		g.mu.Unlock()
		log.Printf("[GiftService] 已加载 %d 个斗鱼礼物配置", len(next))
	}
}

func (g *GiftService) GetGift(giftID string) (GiftMeta, bool) {
	g.mu.RLock()
	needRefresh := time.Since(g.lastFetchAt) > g.ttl
	meta, ok := g.giftMap[giftID]
	g.mu.RUnlock()
	if needRefresh {
		go g.Refresh()
	}
	return meta, ok
}

func (g *GiftService) GetCount() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.giftMap)
}
