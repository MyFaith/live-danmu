package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"live-danmu/server/internal/models"
)

var (
	reValidRoomInput  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
	reDigitsOnly      = regexp.MustCompile(`^\d+$`)
	reHuyaProfile1    = regexp.MustCompile(`"lProfileRoom"\s*:\s*(\d+)`)
	reHuyaProfile2    = regexp.MustCompile(`"profileRoom"\s*:\s*(\d+)`)
	reDouyuRid1       = regexp.MustCompile(`"rid"\s*:\s*(\d+)`)
	reDouyuRid2       = regexp.MustCompile(`"room_id"\s*:\s*(\d+)`)
	reBiliRoomID      = regexp.MustCompile(`"room_id"\s*:\s*(\d+)`)
	roomHTTPClient    = &http.Client{Timeout: 6 * time.Second}
)

func httpGetBytes(ctx context.Context, targetURL, ua string, timeout time.Duration) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := roomHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func ResolveRoomAlias(ctx context.Context, platform models.LivePlatform, input string) string {
	clean := strings.TrimSpace(input)
	if !reValidRoomInput.MatchString(clean) {
		return ""
	}
	if reDigitsOnly.MatchString(clean) {
		return clean
	}

	ua := "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15"
	var targetURL string
	var patterns []*regexp.Regexp
	switch platform {
	case models.PlatformHuya:
		targetURL = "https://m.huya.com/" + url.PathEscape(clean)
		patterns = []*regexp.Regexp{reHuyaProfile1, reHuyaProfile2}
	case models.PlatformDouyu:
		targetURL = "https://m.douyu.com/" + url.PathEscape(clean)
		patterns = []*regexp.Regexp{reDouyuRid1, reDouyuRid2}
	case models.PlatformBilibili:
		targetURL = "https://live.bilibili.com/" + url.PathEscape(clean)
		patterns = []*regexp.Regexp{reBiliRoomID}
	default:
		return ""
	}

	body, err := httpGetBytes(ctx, targetURL, ua, 6*time.Second)
	if err != nil {
		log.Printf("[RoomService] 解析 %s 别名 %s 失败: %v", platform, clean, err)
		return ""
	}
	page := string(body)
	for _, re := range patterns {
		if m := re.FindStringSubmatch(page); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

func fetchDouyuRoomInfo(ctx context.Context, cleanID string) *models.RoomInfo {
	body, err := httpGetBytes(ctx, "https://open.douyucdn.cn/api/RoomApi/room/"+cleanID, "Mozilla/5.0", 6*time.Second)
	if err != nil {
		log.Printf("[RoomService] 获取斗鱼房间 %s 信息失败: %v", cleanID, err)
		return nil
	}
	var parsed struct {
		Error int `json:"error"`
		Data  *struct {
			RoomID     string `json:"room_id"`
			RoomName   string `json:"room_name"`
			OwnerName  string `json:"owner_name"`
			Avatar     string `json:"avatar"`
			RoomThumb  string `json:"room_thumb"`
			RoomStatus string `json:"room_status"`
			HN         *int64 `json:"hn"`
			CateName   string `json:"cate_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Error != 0 || parsed.Data == nil {
		return nil
	}
	d := parsed.Data
	rid := d.RoomID
	if rid == "" {
		rid = cleanID
	}
	rname := d.RoomName
	if rname == "" {
		rname = "房间 " + cleanID
	}
	owner := d.OwnerName
	if owner == "" {
		owner = "未知主播"
	}
	return &models.RoomInfo{
		Platform:  models.PlatformDouyu,
		RoomID:    rid,
		RoomName:  rname,
		OwnerName: owner,
		Avatar:    d.Avatar,
		RoomThumb: d.RoomThumb,
		IsLive:    d.RoomStatus == "1",
		Hot:       d.HN,
		CateName:  d.CateName,
	}
}

func fetchBilibiliRoomInfo(ctx context.Context, cleanID string) *models.RoomInfo {
	body, err := httpGetBytes(ctx, "https://api.live.bilibili.com/room/v1/Room/get_info?room_id="+cleanID, "Mozilla/5.0", 6*time.Second)
	if err != nil {
		log.Printf("[RoomService] 获取 B站 房间 %s 信息失败: %v", cleanID, err)
		return nil
	}
	var parsed struct {
		Code int `json:"code"`
		Data *struct {
			RoomID     int64  `json:"room_id"`
			UID        int64  `json:"uid"`
			Title      string `json:"title"`
			LiveStatus int    `json:"live_status"`
			Online     *int64 `json:"online"`
			AreaName   string `json:"area_name"`
			UserCover  string `json:"user_cover"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Code != 0 || parsed.Data == nil {
		return nil
	}
	d := parsed.Data
	ownerName := "未知主播"
	avatar := ""
	if d.UID > 0 {
		if mb, err := httpGetBytes(ctx, fmt.Sprintf("https://api.live.bilibili.com/live_user/v1/Master/info?uid=%d", d.UID), "Mozilla/5.0", 4*time.Second); err == nil {
			var master struct {
				Data *struct {
					Info *struct {
						Uname string `json:"uname"`
						Face  string `json:"face"`
					} `json:"info"`
				} `json:"data"`
			}
			if json.Unmarshal(mb, &master) == nil && master.Data != nil && master.Data.Info != nil {
				if master.Data.Info.Uname != "" {
					ownerName = master.Data.Info.Uname
				}
				avatar = master.Data.Info.Face
			}
		}
	}
	rid := cleanID
	if d.RoomID > 0 {
		rid = strconv.FormatInt(d.RoomID, 10)
	}
	rname := d.Title
	if rname == "" {
		rname = "房间 " + cleanID
	}
	return &models.RoomInfo{
		Platform:  models.PlatformBilibili,
		RoomID:    rid,
		RoomName:  rname,
		OwnerName: ownerName,
		Avatar:    avatar,
		RoomThumb: d.UserCover,
		IsLive:    d.LiveStatus == 1,
		Hot:       d.Online,
		CateName:  d.AreaName,
	}
}

func fetchHuyaRoomInfo(ctx context.Context, cleanID string) *models.RoomInfo {
	body, err := httpGetBytes(ctx, "https://mp.huya.com/cache.php?m=Live&do=profileRoom&roomid="+cleanID, "Mozilla/5.0", 6*time.Second)
	if err != nil {
		log.Printf("[RoomService] 获取虎牙房间 %s 信息失败: %v", cleanID, err)
		return nil
	}
	var parsed struct {
		Status int `json:"status"`
		Data   *struct {
			LiveStatus  string `json:"liveStatus"`
			ProfileInfo *struct {
				Nick        string `json:"nick"`
				Avatar180   string `json:"avatar180"`
				ProfileRoom int64  `json:"profileRoom"`
			} `json:"profileInfo"`
			LiveData *struct {
				Introduction string `json:"introduction"`
				GameFullName string `json:"gameFullName"`
				TotalCount   *int64 `json:"totalCount"`
				Screenshot   string `json:"screenshot"`
			} `json:"liveData"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Status != 200 || parsed.Data == nil {
		return nil
	}
	p := parsed.Data.ProfileInfo
	l := parsed.Data.LiveData
	rid := cleanID
	owner := "未知主播"
	avatar := ""
	if p != nil {
		if p.ProfileRoom > 0 {
			rid = strconv.FormatInt(p.ProfileRoom, 10)
		}
		if p.Nick != "" {
			owner = p.Nick
		}
		avatar = p.Avatar180
	}
	rname := "房间 " + cleanID
	thumb := ""
	cate := ""
	var hot *int64
	if l != nil {
		if l.Introduction != "" {
			rname = l.Introduction
		}
		thumb = l.Screenshot
		cate = l.GameFullName
		hot = l.TotalCount
	}
	return &models.RoomInfo{
		Platform:  models.PlatformHuya,
		RoomID:    rid,
		RoomName:  rname,
		OwnerName: owner,
		Avatar:    avatar,
		RoomThumb: thumb,
		IsLive:    parsed.Data.LiveStatus == "ON",
		Hot:       hot,
		CateName:  cate,
	}
}

func FetchRoomInfo(ctx context.Context, platform models.LivePlatform, roomIDOrAlias string) *models.RoomInfo {
	resolvedID := ResolveRoomAlias(ctx, platform, roomIDOrAlias)
	if resolvedID == "" {
		return nil
	}
	switch platform {
	case models.PlatformBilibili:
		return fetchBilibiliRoomInfo(ctx, resolvedID)
	case models.PlatformHuya:
		return fetchHuyaRoomInfo(ctx, resolvedID)
	default:
		return fetchDouyuRoomInfo(ctx, resolvedID)
	}
}
