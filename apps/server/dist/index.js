import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { WebSocketServer, WebSocket } from 'ws';
import { DouyuClient } from './douyu/DouyuClient.js';
import { BilibiliClient } from './bilibili/BilibiliClient.js';
import { HuyaClient } from './huya/HuyaClient.js';
import { giftService } from './services/giftService.js';
import { emoteService } from './services/emoteService.js';
import { fetchRoomInfo, resolveRoomAlias } from './services/roomService.js';
function createLiveClient(platform, roomId) {
    if (platform === 'bilibili')
        return new BilibiliClient(roomId);
    if (platform === 'huya')
        return new HuyaClient(roomId);
    return new DouyuClient(roomId);
}
const PORT = Number.parseInt(process.env.PORT || '8080', 10) || 8080;
const __dirname = path.dirname(fileURLToPath(import.meta.url));
const WEB_DIST_DIR = path.resolve(__dirname, '../../web/dist');
const MIME_TYPES = {
    '.html': 'text/html; charset=utf-8',
    '.js': 'application/javascript; charset=utf-8',
    '.css': 'text/css; charset=utf-8',
    '.svg': 'image/svg+xml',
    '.png': 'image/png',
    '.jpg': 'image/jpeg',
    '.json': 'application/json; charset=utf-8',
    '.ico': 'image/x-icon',
};
function sendJson(res, status, body) {
    res.writeHead(status, {
        'Content-Type': 'application/json; charset=utf-8',
        'Access-Control-Allow-Origin': '*',
        'Access-Control-Allow-Methods': 'GET, OPTIONS',
    });
    res.end(JSON.stringify(body));
}
function serveStatic(reqPath, res) {
    if (!fs.existsSync(WEB_DIST_DIR))
        return false;
    const safePath = path.normalize(reqPath).replace(/^(\.\.(\/|\\|$))+/, '');
    let targetFile = path.join(WEB_DIST_DIR, safePath === '/' ? 'index.html' : safePath);
    if (!fs.existsSync(targetFile) || fs.statSync(targetFile).isDirectory()) {
        targetFile = path.join(WEB_DIST_DIR, 'index.html');
    }
    if (!fs.existsSync(targetFile))
        return false;
    const ext = path.extname(targetFile);
    res.writeHead(200, { 'Content-Type': MIME_TYPES[ext] || 'application/octet-stream' });
    fs.createReadStream(targetFile).pipe(res);
    return true;
}
const server = http.createServer(async (req, res) => {
    if (req.method === 'OPTIONS') {
        res.writeHead(204, {
            'Access-Control-Allow-Origin': '*',
            'Access-Control-Allow-Methods': 'GET, OPTIONS',
        });
        res.end();
        return;
    }
    const reqUrl = new URL(req.url || '/', `http://${req.headers.host || 'localhost'}`);
    const pathname = reqUrl.pathname;
    if (pathname === '/api/health') {
        sendJson(res, 200, {
            ok: true,
            giftsLoaded: giftService.getCount(),
            uptime: process.uptime(),
        });
        return;
    }
    const multiRoomMatch = pathname.match(/^\/api\/room\/(douyu|bilibili|huya)\/([a-zA-Z0-9_-]{1,32})$/);
    if (multiRoomMatch) {
        const info = await fetchRoomInfo(multiRoomMatch[1], multiRoomMatch[2]);
        if (!info) {
            sendJson(res, 404, { error: '未找到该直播间信息' });
            return;
        }
        sendJson(res, 200, { data: info });
        return;
    }
    const roomMatch = pathname.match(/^\/api\/room\/([a-zA-Z0-9_-]{1,32})$/);
    if (roomMatch) {
        const info = await fetchRoomInfo('douyu', roomMatch[1]);
        if (!info) {
            sendJson(res, 404, { error: '未找到该直播间信息' });
            return;
        }
        sendJson(res, 200, { data: info });
        return;
    }
    if (serveStatic(pathname, res)) {
        return;
    }
    sendJson(res, 404, { error: 'Not Found' });
});
const wss = new WebSocketServer({ server, path: '/ws' });
function pushEvent(ws, payload) {
    if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify(payload));
    }
}
wss.on('connection', (ws) => {
    let liveClient = null;
    let activeSessionId = 0;
    const cleanupClient = () => {
        if (liveClient) {
            liveClient.destroy();
            liveClient = null;
        }
    };
    ws.on('message', async (raw) => {
        let cmd;
        try {
            cmd = JSON.parse(raw.toString());
        }
        catch {
            pushEvent(ws, { event: 'error', message: '无效的消息格式' });
            return;
        }
        if (cmd.action === 'ping') {
            pushEvent(ws, { event: 'pong' });
            return;
        }
        if (cmd.action === 'unsubscribe') {
            activeSessionId += 1;
            cleanupClient();
            pushEvent(ws, { event: 'status', state: 'disconnected', message: '已断开房间连接' });
            return;
        }
        if (cmd.action === 'subscribe') {
            const platform = cmd.platform === 'bilibili' || cmd.platform === 'huya' ? cmd.platform : 'douyu';
            const inputRoomId = String(cmd.roomId || '').trim();
            if (!/^[a-zA-Z0-9_-]{1,32}$/.test(inputRoomId)) {
                pushEvent(ws, { event: 'error', message: '请输入有效的房间号或英文别名' });
                return;
            }
            const sessionId = ++activeSessionId;
            cleanupClient();
            pushEvent(ws, {
                event: 'status',
                state: 'connecting',
                platform,
                roomId: inputRoomId,
                message: '正在解析房间信息...',
            });
            const roomInfo = await fetchRoomInfo(platform, inputRoomId);
            if (sessionId !== activeSessionId || ws.readyState !== WebSocket.OPEN) {
                return;
            }
            const resolvedId = roomInfo?.roomId || (await resolveRoomAlias(platform, inputRoomId));
            if (sessionId !== activeSessionId || ws.readyState !== WebSocket.OPEN) {
                return;
            }
            if (!resolvedId) {
                pushEvent(ws, {
                    event: 'status',
                    state: 'error',
                    platform,
                    roomId: inputRoomId,
                    message: `未找到房间 "${inputRoomId}"，请检查平台和房间号/别名是否正确`,
                });
                pushEvent(ws, {
                    event: 'error',
                    message: `未找到房间 "${inputRoomId}"，请检查平台和房间号/别名是否正确`,
                });
                return;
            }
            if (roomInfo) {
                pushEvent(ws, { event: 'room', data: roomInfo });
            }
            const client = createLiveClient(platform, resolvedId);
            liveClient = client;
            client.on('status', (statusPayload) => {
                if (sessionId !== activeSessionId)
                    return;
                pushEvent(ws, { event: 'status', ...statusPayload });
            });
            client.on('danmu', (danmu) => {
                if (sessionId !== activeSessionId)
                    return;
                pushEvent(ws, { event: 'danmu', data: danmu });
            });
            client.on('client_error', (msg) => {
                if (sessionId !== activeSessionId)
                    return;
                pushEvent(ws, { event: 'error', message: msg });
            });
            client.start();
        }
    });
    ws.on('close', () => {
        activeSessionId += 1;
        cleanupClient();
    });
});
async function bootstrap() {
    void giftService.init();
    void emoteService.init();
    server.listen(PORT, () => {
        console.log(`[Server] 直播弹幕服务已启动: http://localhost:${PORT}`);
        console.log(`[Server] WebSocket 端点: ws://localhost:${PORT}/ws`);
    });
}
void bootstrap();
