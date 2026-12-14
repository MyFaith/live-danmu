import { EventEmitter } from 'node:events'
import crypto from 'node:crypto'
import zlib from 'node:zlib'
import { WebSocket } from 'ws'
import type { ConnectionState, DanmuMessage } from '@live-danmu/shared'

const HEARTBEAT_INTERVAL_MS = 30_000
const MAX_RECONNECT_ATTEMPTS = 5
const DEFAULT_HOST = 'broadcastlv.chat.bilibili.com'
const DEFAULT_PORT = 443

const MIXIN_ENC_TAB = [
  46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28,
  14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54,
  21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52,
]

interface WbiCache {
  buvid: string
  cookie: string
  imgKey: string
  subKey: string
  fetchedAt: number
}

let wbiCache: WbiCache | null = null

async function getWbiContext(): Promise<WbiCache | null> {
  if (wbiCache && Date.now() - wbiCache.fetchedAt < 10 * 60 * 1000) {
    return wbiCache
  }

  try {
    const spiRes = await fetch('https://api.bilibili.com/x/frontend/finger/spi', {
      headers: { 'User-Agent': 'Mozilla/5.0' },
      signal: AbortSignal.timeout(6000),
    })
    const spiJson = (await spiRes.json()) as { data?: { b_3?: string } }
    const buvid = spiJson.data?.b_3 || ''
    const cookie = buvid ? `buvid3=${buvid}` : ''

    const navRes = await fetch('https://api.bilibili.com/x/web-interface/nav', {
      headers: { 'User-Agent': 'Mozilla/5.0', Cookie: cookie },
      signal: AbortSignal.timeout(6000),
    })
    const navJson = (await navRes.json()) as {
      data?: { wbi_img?: { img_url?: string; sub_url?: string } }
    }
    const imgUrl = navJson.data?.wbi_img?.img_url || ''
    const subUrl = navJson.data?.wbi_img?.sub_url || ''
    if (!imgUrl || !subUrl) return null

    const imgKey = imgUrl.slice(imgUrl.lastIndexOf('/') + 1, imgUrl.lastIndexOf('.'))
    const subKey = subUrl.slice(subUrl.lastIndexOf('/') + 1, subUrl.lastIndexOf('.'))

    wbiCache = { buvid, cookie, imgKey, subKey, fetchedAt: Date.now() }
    return wbiCache
  } catch (err) {
    console.warn('[BilibiliClient] 获取 WBI 密钥失败:', (err as Error).message)
    return null
  }
}

function signWbiQuery(
  params: Record<string, string | number>,
  imgKey: string,
  subKey: string
): string {
  const raw = imgKey + subKey
  const mixinKey = MIXIN_ENC_TAB.map((n) => raw[n] || '')
    .join('')
    .slice(0, 32)
  const wts = Math.round(Date.now() / 1000)
  const full: Record<string, string | number> = { ...params, wts }
  const chrFilter = /[!'()*]/g
  const query = Object.keys(full)
    .sort()
    .map((k) => {
      const v = String(full[k]).replace(chrFilter, '')
      return `${encodeURIComponent(k)}=${encodeURIComponent(v)}`
    })
    .join('&')
  const wRid = crypto
    .createHash('md5')
    .update(query + mixinKey)
    .digest('hex')
  return `${query}&w_rid=${wRid}`
}

async function fetchDanmuServer(
  roomId: number
): Promise<{ host: string; port: number; token: string; buvid: string }> {
  const ctx = await getWbiContext()
  if (!ctx) {
    return { host: DEFAULT_HOST, port: DEFAULT_PORT, token: '', buvid: '' }
  }

  try {
    const qs = signWbiQuery({ id: roomId, type: 0 }, ctx.imgKey, ctx.subKey)
    const res = await fetch(
      `https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?${qs}`,
      {
        headers: {
          'User-Agent': 'Mozilla/5.0',
          Cookie: ctx.cookie,
          Referer: `https://live.bilibili.com/${roomId}`,
        },
        signal: AbortSignal.timeout(6000),
      }
    )
    const json = (await res.json()) as {
      code: number
      data?: {
        token?: string
        host_list?: Array<{ host?: string; wss_port?: number }>
      }
    }
    if (json.code === 0 && json.data?.token) {
      const firstHost = json.data.host_list?.[0]
      return {
        host: firstHost?.host || DEFAULT_HOST,
        port: firstHost?.wss_port || DEFAULT_PORT,
        token: json.data.token,
        buvid: ctx.buvid,
      }
    }
  } catch (err) {
    console.warn('[BilibiliClient] 获取弹幕服务器信息失败:', (err as Error).message)
  }

  return { host: DEFAULT_HOST, port: DEFAULT_PORT, token: '', buvid: ctx.buvid }
}

export class BilibiliClient extends EventEmitter {
  private readonly roomId: string
  private readonly numericRoomId: number
  private ws: WebSocket | null = null
  private heartbeatTimer: NodeJS.Timeout | null = null
  private reconnectTimer: NodeJS.Timeout | null = null
  private destroyed = false
  private reconnectAttempts = 0

  constructor(roomId: string) {
    super()
    this.roomId = roomId
    this.numericRoomId = Number.parseInt(roomId, 10) || 0
  }

  start(): void {
    if (this.destroyed) return
    void this.connect()
  }

  destroy(): void {
    this.destroyed = true
    this.clearTimers()
    if (this.ws) {
      this.ws.removeAllListeners()
      this.ws.close()
      this.ws = null
    }
    this.emitStatus('disconnected', '已停止接收弹幕')
    this.removeAllListeners()
  }

  private async connect(): Promise<void> {
    if (this.destroyed) return
    this.clearTimers()
    this.emitStatus('connecting', `正在连接 B站 弹幕服务器 (房间 ${this.roomId})...`)

    const serverInfo = await fetchDanmuServer(this.numericRoomId)
    if (this.destroyed) return

    const wsUrl = `wss://${serverInfo.host}:${serverInfo.port}/sub`
    const ws = new WebSocket(wsUrl, {
      headers: {
        'User-Agent': 'Mozilla/5.0',
        Origin: 'https://live.bilibili.com',
      },
    })
    this.ws = ws

    ws.on('open', () => {
      if (this.destroyed || this.ws !== ws) return
      const authPayload = JSON.stringify({
        uid: 0,
        roomid: this.numericRoomId,
        protover: 3,
        buvid: serverInfo.buvid,
        platform: 'web',
        type: 2,
        key: serverInfo.token,
      })
      ws.send(this.encodePacket(7, authPayload))
    })

    ws.on('message', (data: Buffer | ArrayBuffer | Buffer[]) => {
      if (this.destroyed || this.ws !== ws) return
      const buf = Buffer.isBuffer(data)
        ? data
        : Array.isArray(data)
          ? Buffer.concat(data)
          : Buffer.from(data)
      this.decodePackets(buf)
    })

    ws.on('error', (err: Error) => {
      if (this.destroyed) return
      console.error(`[BilibiliClient:${this.roomId}] WS error:`, err.message)
      this.emit('client_error', `弹幕连接异常: ${err.message}`)
    })

    ws.on('close', () => {
      if (this.ws === ws) {
        this.ws = null
      }
      this.clearHeartbeat()
      if (this.destroyed) {
        this.emitStatus('disconnected', '已断开弹幕连接')
        return
      }
      this.scheduleReconnect()
    })
  }

  private emitStatus(state: ConnectionState, message?: string): void {
    this.emit('status', { state, platform: 'bilibili', roomId: this.roomId, message })
  }

  private scheduleReconnect(): void {
    if (this.destroyed) return
    if (this.reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
      this.emitStatus('error', '弹幕连接已断开，重连次数已达上限，请手动重新连接')
      return
    }
    this.reconnectAttempts += 1
    const delayMs = Math.min(1000 * 2 ** (this.reconnectAttempts - 1), 15_000)
    this.emitStatus(
      'reconnecting',
      `连接已断开，${Math.round(delayMs / 1000)} 秒后进行第 ${this.reconnectAttempts} 次重连...`
    )
    this.reconnectTimer = setTimeout(() => {
      if (!this.destroyed) {
        void this.connect()
      }
    }, delayMs)
  }

  private startHeartbeat(): void {
    this.clearHeartbeat()
    this.heartbeatTimer = setInterval(() => {
      if (this.ws && this.ws.readyState === WebSocket.OPEN) {
        this.ws.send(this.encodePacket(2, '[object Object]'))
      }
    }, HEARTBEAT_INTERVAL_MS)
  }

  private clearHeartbeat(): void {
    if (this.heartbeatTimer) {
      clearInterval(this.heartbeatTimer)
      this.heartbeatTimer = null
    }
  }

  private clearTimers(): void {
    this.clearHeartbeat()
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  private encodePacket(op: number, body: string): Buffer {
    const bodyBuf = Buffer.from(body, 'utf8')
    const header = Buffer.allocUnsafe(16)
    header.writeInt32BE(16 + bodyBuf.length, 0)
    header.writeInt16BE(16, 4)
    header.writeInt16BE(1, 6)
    header.writeInt32BE(op, 8)
    header.writeInt32BE(1, 12)
    return Buffer.concat([header, bodyBuf])
  }

  private decodePackets(buf: Buffer): void {
    let offset = 0
    while (offset + 16 <= buf.length) {
      const packetLen = buf.readInt32BE(offset)
      const headerLen = buf.readInt16BE(offset + 4)
      const ver = buf.readInt16BE(offset + 6)
      const op = buf.readInt32BE(offset + 8)

      if (packetLen < 16 || offset + packetLen > buf.length) {
        break
      }

      const body = buf.subarray(offset + headerLen, offset + packetLen)

      if (op === 8) {
        this.reconnectAttempts = 0
        this.startHeartbeat()
        this.emitStatus('connected', `已连接到 B站 房间 ${this.roomId}`)
      } else if (op === 5) {
        try {
          if (ver === 2) {
            this.decodePackets(zlib.inflateSync(body))
          } else if (ver === 3) {
            this.decodePackets(zlib.brotliDecompressSync(body))
          } else {
            const text = body.toString('utf8')
            const json = JSON.parse(text) as Record<string, unknown>
            this.handleCommand(json)
          }
        } catch {
          // ignore malformed sub-packet
        }
      }

      offset += packetLen
    }
  }

  private handleCommand(payload: Record<string, unknown>): void {
    const cmd = String(payload.cmd || '')
    const msg = this.mapCommandToDanmu(cmd, payload)
    if (msg) {
      this.emit('danmu', msg)
    }
  }

  private mapCommandToDanmu(
    cmd: string,
    payload: Record<string, unknown>
  ): DanmuMessage | null {
    const baseId = crypto.randomUUID()
    const now = Date.now()

    if (cmd.startsWith('DANMU_MSG')) {
      const info = payload.info as unknown[] | undefined
      if (!Array.isArray(info)) return null
      const metaArr = (info[0] as unknown[]) || []
      const content = String(info[1] ?? '')
      const userArr = (info[2] as unknown[]) || []
      const badgeArr = (info[3] as unknown[]) || []
      const levelArr = (info[4] as unknown[]) || []

      let bigEmoteUrl: string | undefined
      const rawBigEmote = metaArr[13]
      if (
        rawBigEmote &&
        typeof rawBigEmote === 'object' &&
        typeof (rawBigEmote as { url?: unknown }).url === 'string'
      ) {
        bigEmoteUrl = String((rawBigEmote as { url: string }).url).replace(/^http:/, 'https:')
      }

      let emotes: Record<string, string> | undefined
      const extraContainer = metaArr[15] as { extra?: string } | undefined
      if (extraContainer && typeof extraContainer.extra === 'string') {
        try {
          const parsedExtra = JSON.parse(extraContainer.extra) as {
            emots?: Record<string, { url?: string }>
          }
          if (parsedExtra.emots && typeof parsedExtra.emots === 'object') {
            const mapped: Record<string, string> = {}
            for (const [key, val] of Object.entries(parsedExtra.emots)) {
              if (val && typeof val.url === 'string') {
                mapped[key] = val.url.replace(/^http:/, 'https:')
              }
            }
            if (Object.keys(mapped).length > 0) {
              emotes = mapped
            }
          }
        } catch {
          // ignore malformed extra json
        }
      }

      return {
        id: baseId,
        platform: 'bilibili',
        type: 'chat',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(userArr[0] ?? ''),
          nickname: String(userArr[1] ?? '匿名用户'),
          level: Number(levelArr[0] ?? 0) || 0,
          badgeName: badgeArr[1] ? String(badgeArr[1]) : undefined,
          badgeLevel: Number(badgeArr[0] ?? 0) || undefined,
          badgeRoomId: badgeArr[3] ? String(badgeArr[3]) : undefined,
        },
        content,
        emotes,
        bigEmoteUrl,
      }
    }

    if (cmd === 'SEND_GIFT') {
      const data = payload.data as Record<string, unknown> | undefined
      if (!data) return null
      const medal = (data.medal_info as Record<string, unknown>) || {}
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'gift',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(data.uid ?? ''),
          nickname: String(data.uname ?? '匿名用户'),
          level: 0,
          badgeName: medal.medal_name ? String(medal.medal_name) : undefined,
          badgeLevel: Number(medal.medal_level ?? 0) || undefined,
        },
        gift: {
          id: String(data.giftId ?? ''),
          name: String(data.giftName ?? '礼物'),
          count: Number(data.num ?? 1) || 1,
          hits: 1,
          price: Number(data.price ?? 0) || undefined,
        },
      }
    }

    if (cmd === 'INTERACT_WORD') {
      const data = payload.data as Record<string, unknown> | undefined
      if (!data || Number(data.msg_type) !== 1) return null
      const medal = (data.fans_medal as Record<string, unknown>) || {}
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'enter',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(data.uid ?? ''),
          nickname: String(data.uname ?? '匿名用户'),
          level: 0,
          badgeName: medal.medal_name ? String(medal.medal_name) : undefined,
          badgeLevel: Number(medal.medal_level ?? 0) || undefined,
        },
      }
    }

    if (cmd === 'INTERACT_WORD_V2') {
      const data = payload.data as Record<string, unknown> | undefined
      const pbBase64 = typeof data?.pb === 'string' ? data.pb : ''
      if (!pbBase64) return null
      const parsed = this.decodeInteractWordV2(Buffer.from(pbBase64, 'base64'))
      if (!parsed || parsed.msgType !== 1 || !parsed.uname) return null
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'enter',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: parsed.uid,
          nickname: parsed.uname,
          level: 0,
        },
      }
    }

    if (cmd === 'ENTRY_EFFECT') {
      const data = payload.data as Record<string, unknown> | undefined
      if (!data) return null
      const uinfo = (data.uinfo as Record<string, unknown>) || {}
      const base = (uinfo.base as Record<string, unknown>) || {}
      const copy = String(data.copy_writing ?? '')
      const match = copy.match(/<%(.*?)%>/)
      const nickname = String(base.name || (match ? match[1] : '') || '').trim()
      if (!nickname) return null
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'enter',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(data.uid ?? ''),
          nickname,
          level: 0,
        },
      }
    }

    if (cmd === 'SUPER_CHAT_MESSAGE') {
      const data = payload.data as Record<string, unknown> | undefined
      if (!data) return null
      const userInfo = (data.user_info as Record<string, unknown>) || {}
      const medal = (data.medal_info as Record<string, unknown>) || {}
      const price = Number(data.price ?? 0) || 0
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'superchat',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(data.uid ?? ''),
          nickname: String(userInfo.uname ?? '匿名用户'),
          level: Number(userInfo.user_level ?? 0) || 0,
          badgeName: medal.medal_name ? String(medal.medal_name) : undefined,
          badgeLevel: Number(medal.medal_level ?? 0) || undefined,
        },
        content: `[醒目留言 ¥${price}] ${String(data.message ?? '')}`,
      }
    }

    if (cmd === 'ROOM_BLOCK_MSG') {
      const data = payload.data as Record<string, unknown> | undefined
      if (!data) return null
      return {
        id: baseId,
        platform: 'bilibili',
        type: 'ban',
        timestamp: now,
        roomId: this.roomId,
        user: {
          uid: String(data.uid ?? ''),
          nickname: String(data.uname ?? '匿名用户'),
          level: 0,
        },
      }
    }

    return null
  }

  private decodeInteractWordV2(
    buf: Buffer
  ): { uid: string; uname: string; msgType: number } | null {
    let pos = 0
    let uid = ''
    let uname = ''
    let msgType = 0

    const readVarint = (): bigint => {
      let result = 0n
      let shift = 0n
      while (pos < buf.length) {
        const byte = buf[pos++]
        result |= BigInt(byte & 0x7f) << shift
        if ((byte & 0x80) === 0) break
        shift += 7n
      }
      return result
    }

    try {
      while (pos < buf.length) {
        const key = Number(readVarint())
        const fieldNum = key >>> 3
        const wireType = key & 0x07

        if (wireType === 0) {
          const val = readVarint()
          if (fieldNum === 1) uid = val.toString()
          else if (fieldNum === 5) msgType = Number(val)
        } else if (wireType === 2) {
          const len = Number(readVarint())
          if (pos + len > buf.length) break
          if (fieldNum === 2) {
            uname = buf.subarray(pos, pos + len).toString('utf8')
          }
          pos += len
        } else if (wireType === 1) {
          pos += 8
        } else if (wireType === 5) {
          pos += 4
        } else {
          break
        }
      }
      return { uid, uname, msgType }
    } catch {
      return null
    }
  }
}
