const GIFT_CONFIG_URL = 'https://webconf.douyucdn.cn/resource/common/prop_gift_list/prop_gift_config.json';
class GiftService {
    giftMap = new Map();
    lastFetchAt = 0;
    ttlMs = 60 * 60 * 1000; // 1 hour
    async init() {
        await this.refresh();
    }
    async refresh() {
        try {
            const res = await fetch(GIFT_CONFIG_URL, {
                headers: { 'User-Agent': 'Mozilla/5.0' },
                signal: AbortSignal.timeout(8000),
            });
            if (!res.ok)
                return;
            const text = await res.text();
            const start = text.indexOf('(');
            const end = text.lastIndexOf(')');
            if (start === -1 || end === -1 || end <= start)
                return;
            const json = JSON.parse(text.slice(start + 1, end));
            if (json.error !== 0 || !json.data)
                return;
            const nextMap = new Map();
            for (const [id, info] of Object.entries(json.data)) {
                if (!info?.name)
                    continue;
                nextMap.set(id, {
                    id,
                    name: info.name,
                    price: typeof info.pc === 'number' ? info.pc : undefined,
                    icon: info.himg || info.bimg || undefined,
                });
            }
            if (nextMap.size > 0) {
                this.giftMap = nextMap;
                this.lastFetchAt = Date.now();
                console.log(`[GiftService] 已加载 ${nextMap.size} 个斗鱼礼物配置`);
            }
        }
        catch (err) {
            console.warn('[GiftService] 拉取礼物配置失败:', err.message);
        }
    }
    getGift(giftId) {
        if (Date.now() - this.lastFetchAt > this.ttlMs) {
            void this.refresh();
        }
        return this.giftMap.get(giftId);
    }
    getCount() {
        return this.giftMap.size;
    }
}
export const giftService = new GiftService();
