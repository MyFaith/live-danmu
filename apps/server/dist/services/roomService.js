async function fetchDouyuRoomInfo(cleanId) {
    try {
        const res = await fetch(`https://open.douyucdn.cn/api/RoomApi/room/${cleanId}`, {
            headers: { 'User-Agent': 'Mozilla/5.0' },
            signal: AbortSignal.timeout(6000),
        });
        if (!res.ok)
            return null;
        const json = (await res.json());
        if (json.error !== 0 || !json.data) {
            return null;
        }
        const d = json.data;
        return {
            platform: 'douyu',
            roomId: String(d.room_id || cleanId),
            roomName: d.room_name || `房间 ${cleanId}`,
            ownerName: d.owner_name || '未知主播',
            avatar: d.avatar || undefined,
            roomThumb: d.room_thumb || undefined,
            isLive: d.room_status === '1',
            hot: typeof d.hn === 'number' ? d.hn : undefined,
            cateName: d.cate_name || undefined,
        };
    }
    catch (err) {
        console.warn(`[RoomService] 获取斗鱼房间 ${cleanId} 信息失败:`, err.message);
        return null;
    }
}
async function fetchBilibiliRoomInfo(cleanId) {
    try {
        const res = await fetch(`https://api.live.bilibili.com/room/v1/Room/get_info?room_id=${cleanId}`, {
            headers: { 'User-Agent': 'Mozilla/5.0' },
            signal: AbortSignal.timeout(6000),
        });
        if (!res.ok)
            return null;
        const json = (await res.json());
        if (json.code !== 0 || !json.data) {
            return null;
        }
        const d = json.data;
        let ownerName = '未知主播';
        let avatar;
        if (d.uid) {
            try {
                const masterRes = await fetch(`https://api.live.bilibili.com/live_user/v1/Master/info?uid=${d.uid}`, {
                    headers: { 'User-Agent': 'Mozilla/5.0' },
                    signal: AbortSignal.timeout(4000),
                });
                if (masterRes.ok) {
                    const masterJson = (await masterRes.json());
                    ownerName = masterJson.data?.info?.uname || ownerName;
                    avatar = masterJson.data?.info?.face || undefined;
                }
            }
            catch {
                // ignore master info timeout
            }
        }
        return {
            platform: 'bilibili',
            roomId: String(d.room_id || cleanId),
            roomName: d.title || `房间 ${cleanId}`,
            ownerName,
            avatar,
            roomThumb: d.user_cover || undefined,
            isLive: d.live_status === 1,
            hot: typeof d.online === 'number' ? d.online : undefined,
            cateName: d.area_name || undefined,
        };
    }
    catch (err) {
        console.warn(`[RoomService] 获取 B站 房间 ${cleanId} 信息失败:`, err.message);
        return null;
    }
}
async function fetchHuyaRoomInfo(cleanId) {
    try {
        const res = await fetch(`https://mp.huya.com/cache.php?m=Live&do=profileRoom&roomid=${cleanId}`, {
            headers: { 'User-Agent': 'Mozilla/5.0' },
            signal: AbortSignal.timeout(6000),
        });
        if (!res.ok)
            return null;
        const json = (await res.json());
        if (json.status !== 200 || !json.data) {
            return null;
        }
        const p = json.data.profileInfo;
        const l = json.data.liveData;
        return {
            platform: 'huya',
            roomId: String(p?.profileRoom || cleanId),
            roomName: l?.introduction || `房间 ${cleanId}`,
            ownerName: p?.nick || '未知主播',
            avatar: p?.avatar180 || undefined,
            roomThumb: l?.screenshot || undefined,
            isLive: json.data.liveStatus === 'ON',
            hot: typeof l?.totalCount === 'number' ? l.totalCount : undefined,
            cateName: l?.gameFullName || undefined,
        };
    }
    catch (err) {
        console.warn(`[RoomService] 获取虎牙房间 ${cleanId} 信息失败:`, err.message);
        return null;
    }
}
export async function resolveRoomAlias(platform, input) {
    const clean = input.trim();
    if (!/^[a-zA-Z0-9_-]{1,32}$/.test(clean)) {
        return null;
    }
    if (/^\d+$/.test(clean)) {
        return clean;
    }
    const ua = 'Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15';
    try {
        if (platform === 'huya') {
            const html = await fetch(`https://m.huya.com/${encodeURIComponent(clean)}`, {
                headers: { 'User-Agent': ua },
                signal: AbortSignal.timeout(6000),
            }).then((r) => r.text());
            const match = html.match(/"lProfileRoom"\s*:\s*(\d+)/) || html.match(/"profileRoom"\s*:\s*(\d+)/);
            return match ? match[1] : null;
        }
        if (platform === 'douyu') {
            const html = await fetch(`https://m.douyu.com/${encodeURIComponent(clean)}`, {
                headers: { 'User-Agent': ua },
                signal: AbortSignal.timeout(6000),
            }).then((r) => r.text());
            const match = html.match(/"rid"\s*:\s*(\d+)/) || html.match(/"room_id"\s*:\s*(\d+)/);
            return match ? match[1] : null;
        }
        if (platform === 'bilibili') {
            const html = await fetch(`https://live.bilibili.com/${encodeURIComponent(clean)}`, {
                headers: { 'User-Agent': ua },
                signal: AbortSignal.timeout(6000),
            }).then((r) => r.text());
            const match = html.match(/"room_id"\s*:\s*(\d+)/);
            return match ? match[1] : null;
        }
    }
    catch (err) {
        console.warn(`[RoomService] 解析 ${platform} 别名 ${clean} 失败:`, err.message);
    }
    return null;
}
export async function fetchRoomInfo(platform, roomIdOrAlias) {
    const resolvedId = await resolveRoomAlias(platform, roomIdOrAlias);
    if (!resolvedId) {
        return null;
    }
    if (platform === 'bilibili') {
        return fetchBilibiliRoomInfo(resolvedId);
    }
    if (platform === 'huya') {
        return fetchHuyaRoomInfo(resolvedId);
    }
    return fetchDouyuRoomInfo(resolvedId);
}
