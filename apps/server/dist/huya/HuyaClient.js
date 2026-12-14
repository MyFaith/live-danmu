import { EventEmitter } from 'node:events';
import crypto from 'node:crypto';
import { WebSocket } from 'ws';
import { JceReader, JceWriter } from './jce.js';
const HUYA_WS_URL = 'wss://cdnws.api.huya.com';
const HEARTBEAT_INTERVAL_MS = 55_000;
const MAX_RECONNECT_ATTEMPTS = 5;
const HUYA_GIFT_FALLBACK = {
    '4': '虎粮',
    '10': '小星星',
    '20269': '粉丝荧光棒',
    '20271': '点赞',
    '20273': '宝剑',
    '20275': '魔法书',
    '20277': '荧光棒',
    '20699': '超粉虎粮',
};
async function fetchHuyaChannelInfo(roomId) {
    try {
        const res = await fetch(`https://mp.huya.com/cache.php?m=Live&do=profileRoom&roomid=${roomId}`, {
            headers: { 'User-Agent': 'Mozilla/5.0' },
            signal: AbortSignal.timeout(6000),
        });
        if (!res.ok)
            return null;
        const json = (await res.json());
        if (json.status !== 200 || !json.data)
            return null;
        const ch = json.data.liveData?.channel ||
            json.data.liveData?.liveChannel ||
            json.data.profileInfo?.yyid;
        if (!ch)
            return null;
        const chStr = String(ch);
        return {
            channelId: chStr,
            subChannelId: String(json.data.liveData?.liveChannel || chStr),
        };
    }
    catch (err) {
        console.warn(`[HuyaClient:${roomId}] 获取频道信息失败:`, err.message);
        return null;
    }
}
export class HuyaClient extends EventEmitter {
    roomId;
    ws = null;
    heartbeatTimer = null;
    reconnectTimer = null;
    destroyed = false;
    reconnectAttempts = 0;
    constructor(roomId) {
        super();
        this.roomId = roomId;
    }
    start() {
        if (this.destroyed)
            return;
        void this.connect();
    }
    destroy() {
        this.destroyed = true;
        this.clearTimers();
        if (this.ws) {
            this.ws.removeAllListeners();
            this.ws.close();
            this.ws = null;
        }
        this.emitStatus('disconnected', '已停止接收弹幕');
        this.removeAllListeners();
    }
    async connect() {
        if (this.destroyed)
            return;
        this.clearTimers();
        this.emitStatus('connecting', `正在连接虎牙弹幕服务器 (房间 ${this.roomId})...`);
        const channelInfo = await fetchHuyaChannelInfo(this.roomId);
        if (this.destroyed)
            return;
        if (!channelInfo) {
            this.emitStatus('error', `未找到虎牙房间 ${this.roomId}，请确认房间号是否正确`);
            return;
        }
        const ws = new WebSocket(HUYA_WS_URL, {
            headers: {
                'User-Agent': 'Mozilla/5.0',
                Origin: 'https://www.huya.com',
            },
        });
        this.ws = ws;
        ws.on('open', () => {
            if (this.destroyed || this.ws !== ws)
                return;
            const reg = new JceWriter();
            reg.writeStringList([`live:${channelInfo.channelId}`, `chat:${channelInfo.subChannelId}`], 0);
            reg.writeString('', 1);
            const cmd = new JceWriter();
            cmd.writeInt32(16, 0);
            cmd.writeBytes(reg.toBuffer(), 1);
            ws.send(cmd.toBuffer());
        });
        ws.on('message', (data) => {
            if (this.destroyed || this.ws !== ws)
                return;
            const buf = Buffer.isBuffer(data)
                ? data
                : Array.isArray(data)
                    ? Buffer.concat(data)
                    : Buffer.from(data);
            this.handlePacket(buf);
        });
        ws.on('error', (err) => {
            if (this.destroyed)
                return;
            console.error(`[HuyaClient:${this.roomId}] WS error:`, err.message);
            this.emit('client_error', `弹幕连接异常: ${err.message}`);
        });
        ws.on('close', () => {
            if (this.ws === ws) {
                this.ws = null;
            }
            this.clearHeartbeat();
            if (this.destroyed) {
                this.emitStatus('disconnected', '已断开弹幕连接');
                return;
            }
            this.scheduleReconnect();
        });
    }
    emitStatus(state, message) {
        this.emit('status', { state, platform: 'huya', roomId: this.roomId, message });
    }
    scheduleReconnect() {
        if (this.destroyed)
            return;
        if (this.reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
            this.emitStatus('error', '弹幕连接已断开，重连次数已达上限，请手动重新连接');
            return;
        }
        this.reconnectAttempts += 1;
        const delayMs = Math.min(1000 * 2 ** (this.reconnectAttempts - 1), 15_000);
        this.emitStatus('reconnecting', `连接已断开，${Math.round(delayMs / 1000)} 秒后进行第 ${this.reconnectAttempts} 次重连...`);
        this.reconnectTimer = setTimeout(() => {
            if (!this.destroyed) {
                void this.connect();
            }
        }, delayMs);
    }
    startHeartbeat() {
        this.clearHeartbeat();
        this.heartbeatTimer = setInterval(() => {
            if (this.ws && this.ws.readyState === WebSocket.OPEN) {
                const hb = new JceWriter();
                hb.writeInt32(18, 0);
                this.ws.send(hb.toBuffer());
            }
        }, HEARTBEAT_INTERVAL_MS);
    }
    clearHeartbeat() {
        if (this.heartbeatTimer) {
            clearInterval(this.heartbeatTimer);
            this.heartbeatTimer = null;
        }
    }
    clearTimers() {
        this.clearHeartbeat();
        if (this.reconnectTimer) {
            clearTimeout(this.reconnectTimer);
            this.reconnectTimer = null;
        }
    }
    handlePacket(buf) {
        try {
            const top = new JceReader(buf).readAllTags();
            const cmdType = top[0];
            // 17 = EWSCmdS2C_RegisterGroupRsp
            if (cmdType === 17) {
                this.reconnectAttempts = 0;
                this.startHeartbeat();
                this.emitStatus('connected', `已连接到虎牙房间 ${this.roomId}`);
                return;
            }
            // 7 = EWSCmdS2C_MsgPushReq
            if (cmdType === 7 && Buffer.isBuffer(top[1])) {
                const push = new JceReader(top[1]).readAllTags();
                const uri = push[1];
                const payload = push[2];
                if (!Buffer.isBuffer(payload))
                    return;
                if (uri === 1400) {
                    this.handleMessageNotice(payload);
                }
                else if (uri === 6501) {
                    this.handleGiftNotice(payload);
                }
                else if (uri === 6110) {
                    this.handleEnterNotice(payload);
                }
            }
        }
        catch {
            // ignore malformed JCE frame
        }
    }
    handleMessageNotice(payload) {
        const notice = new JceReader(payload).readAllTags();
        const sender = notice[0];
        const content = typeof notice[3] === 'string' ? notice[3] : '';
        if (!content)
            return;
        const nickname = typeof sender?.[2] === 'string' && sender[2] ? sender[2] : '匿名用户';
        const uid = sender?.[0] !== undefined ? String(sender[0]) : '';
        const msg = {
            id: crypto.randomUUID(),
            platform: 'huya',
            type: 'chat',
            timestamp: Date.now(),
            roomId: this.roomId,
            user: {
                uid,
                nickname,
                level: 0,
            },
            content,
        };
        this.emit('danmu', msg);
    }
    handleGiftNotice(payload) {
        const gift = new JceReader(payload).readAllTags();
        const itemId = gift[0] !== undefined ? String(gift[0]) : '';
        const count = typeof gift[2] === 'number' && gift[2] > 0 ? gift[2] : 1;
        const uid = gift[4] !== undefined ? String(gift[4]) : '';
        const nickname = typeof gift[6] === 'string' && gift[6] ? gift[6] : '匿名用户';
        const hits = typeof gift[9] === 'number' && gift[9] > 1 ? gift[9] : 1;
        const giftName = (typeof gift[20] === 'string' && gift[20]) ||
            (typeof gift[15] === 'string' && gift[15]) ||
            HUYA_GIFT_FALLBACK[itemId] ||
            `礼物 #${itemId || '未知'}`;
        const msg = {
            id: crypto.randomUUID(),
            platform: 'huya',
            type: 'gift',
            timestamp: Date.now(),
            roomId: this.roomId,
            user: {
                uid,
                nickname,
                level: 0,
            },
            gift: {
                id: itemId,
                name: giftName,
                count,
                hits,
            },
        };
        this.emit('danmu', msg);
    }
    handleEnterNotice(payload) {
        const enter = new JceReader(payload).readAllTags();
        const uid = enter[0] !== undefined ? String(enter[0]) : '';
        const nickname = typeof enter[1] === 'string' && enter[1] ? enter[1] : '';
        if (!nickname)
            return;
        const noble = enter[3];
        const nobleName = typeof noble?.[3] === 'string' && noble[3] ? noble[3] : undefined;
        const msg = {
            id: crypto.randomUUID(),
            platform: 'huya',
            type: 'enter',
            timestamp: Date.now(),
            roomId: this.roomId,
            user: {
                uid,
                nickname,
                level: 0,
                badgeName: nobleName,
                badgeLevel: nobleName ? 1 : undefined,
            },
        };
        this.emit('danmu', msg);
    }
}
