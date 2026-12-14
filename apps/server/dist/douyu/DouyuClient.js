import net from 'node:net';
import { EventEmitter } from 'node:events';
import crypto from 'node:crypto';
import { giftService } from '../services/giftService.js';
import { emoteService } from '../services/emoteService.js';
const DOUYU_HOST = 'danmuproxy.douyu.com';
const DOUYU_PORT = 8601;
const HEARTBEAT_INTERVAL_MS = 40_000;
const MAX_PACKET_SIZE = 1024 * 1024; // 1MB guard
const MAX_RECONNECT_ATTEMPTS = 5;
export class DouyuClient extends EventEmitter {
    roomId;
    socket = null;
    heartbeatTimer = null;
    reconnectTimer = null;
    buffer = Buffer.alloc(0);
    destroyed = false;
    reconnectAttempts = 0;
    constructor(roomId) {
        super();
        this.roomId = roomId;
    }
    start() {
        if (this.destroyed)
            return;
        this.clearTimers();
        this.buffer = Buffer.alloc(0);
        this.emitStatus('connecting', `正在连接斗鱼弹幕服务器 (房间 ${this.roomId})...`);
        const socket = net.connect(DOUYU_PORT, DOUYU_HOST);
        this.socket = socket;
        socket.on('connect', () => {
            if (this.destroyed || this.socket !== socket)
                return;
            this.reconnectAttempts = 0;
            this.sendPacket(`type@=loginreq/roomid@=${this.roomId}/`);
            this.sendPacket(`type@=joingroup/rid@=${this.roomId}/gid@=-9999/`);
            this.startHeartbeat();
            this.emitStatus('connected', `已连接到房间 ${this.roomId}`);
        });
        socket.on('data', (chunk) => {
            if (this.destroyed || this.socket !== socket)
                return;
            this.handleData(chunk);
        });
        socket.on('error', (err) => {
            if (this.destroyed)
                return;
            console.error(`[DouyuClient:${this.roomId}] Socket error:`, err.message);
            this.emit('client_error', `弹幕连接异常: ${err.message}`);
        });
        socket.on('close', () => {
            if (this.socket === socket) {
                this.socket = null;
            }
            this.clearHeartbeat();
            if (this.destroyed) {
                this.emitStatus('disconnected', '已断开弹幕连接');
                return;
            }
            this.scheduleReconnect();
        });
    }
    destroy() {
        this.destroyed = true;
        this.clearTimers();
        if (this.socket) {
            this.socket.removeAllListeners();
            this.socket.destroy();
            this.socket = null;
        }
        this.buffer = Buffer.alloc(0);
        this.emitStatus('disconnected', '已停止接收弹幕');
        this.removeAllListeners();
    }
    emitStatus(state, message) {
        this.emit('status', { state, platform: 'douyu', roomId: this.roomId, message });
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
                this.start();
            }
        }, delayMs);
    }
    startHeartbeat() {
        this.clearHeartbeat();
        this.heartbeatTimer = setInterval(() => {
            this.sendPacket('type@=mrkl/');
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
    sendPacket(payload) {
        if (!this.socket || this.socket.destroyed)
            return;
        const payloadBuf = Buffer.from(payload, 'utf8');
        const bodyLen = 4 + 4 + payloadBuf.length + 1;
        const packet = Buffer.allocUnsafe(4 + bodyLen);
        packet.writeInt32LE(bodyLen, 0); // packet length
        packet.writeInt32LE(bodyLen, 4); // code (mirrors length)
        packet.writeInt32LE(0x000002b1, 8); // client -> server magic (689)
        payloadBuf.copy(packet, 12);
        packet.writeUInt8(0, 12 + payloadBuf.length); // null terminator
        this.socket.write(packet);
    }
    handleData(chunk) {
        this.buffer = this.buffer.length === 0 ? chunk : Buffer.concat([this.buffer, chunk]);
        while (this.buffer.length >= 4) {
            const packetLen = this.buffer.readInt32LE(0);
            if (packetLen < 8 || packetLen > MAX_PACKET_SIZE) {
                // Corrupted stream frame; reset buffer to recover
                this.buffer = Buffer.alloc(0);
                break;
            }
            if (this.buffer.length < 4 + packetLen) {
                // Wait for remaining bytes
                break;
            }
            // Skip 4-byte length + 4-byte code + 4-byte header = 12 bytes total
            const payloadStart = 12;
            const payloadEnd = 4 + packetLen;
            if (payloadEnd > payloadStart) {
                let rawPayload = this.buffer.subarray(payloadStart, payloadEnd).toString('utf8');
                if (rawPayload.endsWith('\0')) {
                    rawPayload = rawPayload.slice(0, -1);
                }
                this.processPayload(rawPayload);
            }
            this.buffer = this.buffer.subarray(4 + packetLen);
        }
    }
    processPayload(raw) {
        const body = this.parseSTT(raw);
        if (!body || !body.type)
            return;
        const message = this.mapToDanmuMessage(body);
        if (message) {
            this.emit('danmu', message);
        }
    }
    parseSTT(raw) {
        if (!raw)
            return null;
        const result = {};
        const pairs = raw.split('/');
        for (const pair of pairs) {
            if (!pair)
                continue;
            const sepIdx = pair.indexOf('@=');
            if (sepIdx <= 0)
                continue;
            const key = pair.slice(0, sepIdx).trim();
            const value = pair
                .slice(sepIdx + 2)
                .replace(/@S/g, '/')
                .replace(/@A/g, '@');
            if (key) {
                result[key] = value;
            }
        }
        return Object.keys(result).length > 0 ? result : null;
    }
    mapToDanmuMessage(body) {
        const typeMap = {
            chatmsg: 'chat',
            dgb: 'gift',
            uenter: 'enter',
            ssd: 'superchat',
            upgrade: 'rankup',
            newblackres: 'ban',
            blab: 'badgeup',
        };
        const mappedType = typeMap[body.type];
        if (!mappedType)
            return null;
        const level = Number.parseInt(body.level || '0', 10) || 0;
        const badgeLevel = Number.parseInt(body.bl || '0', 10) || 0;
        const user = {
            uid: body.uid || '',
            nickname: body.nn || '匿名用户',
            level,
            badgeName: body.bnn || undefined,
            badgeLevel: badgeLevel > 0 ? badgeLevel : undefined,
            badgeRoomId: body.brid || undefined,
        };
        const base = {
            id: crypto.randomUUID(),
            platform: 'douyu',
            type: mappedType,
            timestamp: Date.now(),
            roomId: this.roomId,
            user,
        };
        switch (mappedType) {
            case 'chat':
                base.content = body.txt || '';
                base.emotes = emoteService.extractDouyuEmotes(base.content);
                break;
            case 'superchat':
                base.content = body.content || body.txt || '';
                break;
            case 'gift': {
                const gfid = body.gfid || '';
                const meta = giftService.getGift(gfid);
                const hits = Number.parseInt(body.hits || '1', 10) || 1;
                const count = Number.parseInt(body.gfcnt || '1', 10) || 1;
                base.gift = {
                    id: gfid,
                    name: meta?.name || `礼物 #${gfid || '未知'}`,
                    count,
                    hits,
                    price: meta?.price,
                    icon: meta?.icon,
                };
                break;
            }
            case 'rankup':
                base.meta = {
                    prevLevel: Math.max(0, level - 1),
                    newLevel: level,
                };
                break;
            case 'badgeup': {
                const prevLevel = Number.parseInt(body.lbl || '0', 10) || 0;
                base.meta = {
                    prevLevel,
                    newLevel: badgeLevel,
                };
                break;
            }
            case 'enter':
            case 'ban':
                break;
        }
        return base;
    }
}
