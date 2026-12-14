const DOUYU_EMOTE_URL = 'https://msg.douyu.com/wbapi/web/emotion';
class EmoteService {
    douyuEmoteMap = new Map();
    lastFetchAt = 0;
    ttlMs = 60 * 60 * 1000; // 1 hour
    async init() {
        await this.refreshDouyu();
    }
    async refreshDouyu() {
        try {
            const res = await fetch(DOUYU_EMOTE_URL, {
                headers: {
                    'User-Agent': 'Mozilla/5.0',
                    Referer: 'https://www.douyu.com/',
                },
                signal: AbortSignal.timeout(8000),
            });
            if (!res.ok)
                return;
            const json = (await res.json());
            if (!Array.isArray(json.emotion))
                return;
            const nextMap = new Map();
            for (const pkg of json.emotion) {
                if (!pkg?.em)
                    continue;
                for (const [key, item] of Object.entries(pkg.em)) {
                    if (!item?.img_url)
                        continue;
                    const url = item.img_url.replace(/^http:/, 'https:');
                    const bracketKey = key.startsWith('[') && key.endsWith(']') ? key : `[${key}]`;
                    nextMap.set(bracketKey, url);
                    if (item.simple_name) {
                        const simpleBracket = item.simple_name.startsWith('[') && item.simple_name.endsWith(']')
                            ? item.simple_name
                            : `[${item.simple_name}]`;
                        nextMap.set(simpleBracket, url);
                    }
                }
            }
            if (nextMap.size > 0) {
                this.douyuEmoteMap = nextMap;
                this.lastFetchAt = Date.now();
                console.log(`[EmoteService] 已加载 ${nextMap.size} 个斗鱼官方表情`);
            }
        }
        catch (err) {
            console.warn('[EmoteService] 拉取斗鱼表情配置失败:', err.message);
        }
    }
    extractDouyuEmotes(content) {
        if (!content)
            return undefined;
        if (Date.now() - this.lastFetchAt > this.ttlMs) {
            void this.refreshDouyu();
        }
        const matches = content.match(/\[[^\[\]\s]{1,24}\]/g);
        if (!matches || matches.length === 0)
            return undefined;
        const found = {};
        for (const token of matches) {
            const url = this.douyuEmoteMap.get(token);
            if (url) {
                found[token] = url;
            }
        }
        return Object.keys(found).length > 0 ? found : undefined;
    }
}
export const emoteService = new EmoteService();
