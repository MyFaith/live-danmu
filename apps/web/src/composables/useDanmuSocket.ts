import { computed, onUnmounted, ref, type Ref } from 'vue'
import type {
  ClientCommand,
  ConnectionState,
  DanmuMessage,
  LivePlatform,
  RoomInfo,
  ServerPushEvent,
} from '@live-danmu/shared'

const DEFAULT_MAX_MESSAGES = 500
const HISTORY_KEY = 'live_danmu_recent_rooms_v2'
const LAST_ROOM_KEY = 'live_danmu_last_room_v2'

export interface RecentRoom {
  platform: LivePlatform
  roomId: string
  ownerName?: string
  roomName?: string
}

function loadRecentRooms(): RecentRoom[] {
  try {
    const raw = localStorage.getItem(HISTORY_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter(
        (item): item is RecentRoom =>
          item &&
          typeof item.roomId === 'string' &&
          (item.platform === 'douyu' ||
            item.platform === 'bilibili' ||
            item.platform === 'huya')
      )
      .slice(0, 6)
  } catch {
    return []
  }
}

function loadLastTarget(recent: RecentRoom[]): { platform: LivePlatform; roomId: string } {
  try {
    const raw = localStorage.getItem(LAST_ROOM_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as { platform?: LivePlatform; roomId?: string }
      if (
        (parsed.platform === 'douyu' ||
          parsed.platform === 'bilibili' ||
          parsed.platform === 'huya') &&
        parsed.roomId &&
        /^[a-zA-Z0-9_-]{1,32}$/.test(parsed.roomId)
      ) {
        return { platform: parsed.platform, roomId: parsed.roomId }
      }
    }
  } catch {
    // ignore storage access errors
  }
  if (recent[0]) {
    return { platform: recent[0].platform, roomId: recent[0].roomId }
  }
  return { platform: 'douyu', roomId: '' }
}

export function useDanmuSocket(maxMessagesLimit?: Ref<number>) {
  const initialRecent = loadRecentRooms()
  const initialTarget = loadLastTarget(initialRecent)

  const connectionState = ref<ConnectionState>('disconnected')
  const statusText = ref<string>('未连接直播间')
  const errorMessage = ref<string>('')
  const currentPlatform = ref<LivePlatform>(initialTarget.platform)
  const currentRoomId = ref<string>(initialTarget.roomId)
  const roomInfo = ref<RoomInfo | null>(null)
  const messages = ref<DanmuMessage[]>([])
  const recentRooms = ref<RecentRoom[]>(initialRecent)

  const stats = ref({
    total: 0,
    chat: 0,
    gift: 0,
    enter: 0,
  })

  let ws: WebSocket | null = null
  let pendingTarget: { platform: LivePlatform; roomId: string } | null = null
  let heartbeatTimer: number | null = null
  let manuallyClosed = false

  const isConnected = computed(() => connectionState.value === 'connected')
  const isConnecting = computed(
    () => connectionState.value === 'connecting' || connectionState.value === 'reconnecting'
  )

  function saveRecentRoom(room: RecentRoom) {
    const filtered = recentRooms.value.filter(
      (item) => !(item.platform === room.platform && item.roomId === room.roomId)
    )
    recentRooms.value = [room, ...filtered].slice(0, 6)
    try {
      localStorage.setItem(HISTORY_KEY, JSON.stringify(recentRooms.value))
    } catch {
      // ignore storage quota errors
    }
  }

  function sendCommand(cmd: ClientCommand) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(cmd))
    }
  }

  function startHeartbeat() {
    stopHeartbeat()
    heartbeatTimer = window.setInterval(() => {
      sendCommand({ action: 'ping' })
    }, 25_000)
  }

  function stopHeartbeat() {
    if (heartbeatTimer !== null) {
      clearInterval(heartbeatTimer)
      heartbeatTimer = null
    }
  }

  function ensureSocket(): void {
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      return
    }

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const wsUrl = `${protocol}//${window.location.host}/ws`
    ws = new WebSocket(wsUrl)

    ws.onopen = () => {
      errorMessage.value = ''
      startHeartbeat()
      if (pendingTarget) {
        sendCommand({
          action: 'subscribe',
          platform: pendingTarget.platform,
          roomId: pendingTarget.roomId,
        })
      }
    }

    ws.onmessage = (event) => {
      let payload: ServerPushEvent
      try {
        payload = JSON.parse(event.data as string) as ServerPushEvent
      } catch {
        return
      }

      switch (payload.event) {
        case 'status':
          connectionState.value = payload.state
          if (payload.message) {
            statusText.value = payload.message
          }
          break
        case 'room':
          roomInfo.value = payload.data
          saveRecentRoom({
            platform: payload.data.platform,
            roomId: payload.data.roomId,
            ownerName: payload.data.ownerName,
            roomName: payload.data.roomName,
          })
          break
        case 'danmu':
          pushMessage(payload.data)
          break
        case 'error':
          errorMessage.value = payload.message
          break
        case 'pong':
          break
      }
    }

    ws.onerror = () => {
      errorMessage.value = '无法连接到弹幕服务，请确认服务是否正常运行'
      connectionState.value = 'error'
      statusText.value = '服务连接异常'
    }

    ws.onclose = () => {
      stopHeartbeat()
      ws = null
      if (!manuallyClosed && pendingTarget) {
        connectionState.value = 'reconnecting'
        statusText.value = '与服务断开，正在尝试重新连接...'
        window.setTimeout(() => {
          if (!manuallyClosed && pendingTarget) {
            ensureSocket()
          }
        }, 3000)
      }
    }
  }

  function pushMessage(msg: DanmuMessage) {
    const limit = maxMessagesLimit?.value || DEFAULT_MAX_MESSAGES
    const next = [...messages.value, msg]
    if (next.length > limit) {
      next.splice(0, next.length - limit)
    }
    messages.value = next

    stats.value.total += 1
    if (msg.type === 'chat' || msg.type === 'superchat') stats.value.chat += 1
    else if (msg.type === 'gift') stats.value.gift += 1
    else if (msg.type === 'enter') stats.value.enter += 1
  }

  function connectRoom(roomIdInput: string, platform: LivePlatform = currentPlatform.value) {
    const clean = roomIdInput.trim()
    if (!/^[a-zA-Z0-9_-]{1,32}$/.test(clean)) {
      errorMessage.value = '请输入有效的房间号或英文别名（仅限字母、数字、下划线或连字符）'
      return
    }

    manuallyClosed = false
    errorMessage.value = ''
    currentPlatform.value = platform
    currentRoomId.value = clean
    try {
      localStorage.setItem(LAST_ROOM_KEY, JSON.stringify({ platform, roomId: clean }))
    } catch {
      // ignore storage access errors
    }
    pendingTarget = { platform, roomId: clean }
    roomInfo.value = null
    connectionState.value = 'connecting'
    const platformLabel =
      platform === 'bilibili' ? 'B站' : platform === 'huya' ? '虎牙' : '斗鱼'
    statusText.value = `正在连接${platformLabel}房间 ${clean}...`
    saveRecentRoom({ platform, roomId: clean })

    ensureSocket()
    if (ws && ws.readyState === WebSocket.OPEN) {
      sendCommand({ action: 'subscribe', platform, roomId: clean })
    }
  }

  function disconnectRoom() {
    manuallyClosed = true
    pendingTarget = null
    sendCommand({ action: 'unsubscribe' })
    connectionState.value = 'disconnected'
    statusText.value = '已停止接收弹幕'
  }

  function clearMessages() {
    messages.value = []
    stats.value = { total: 0, chat: 0, gift: 0, enter: 0 }
  }

  onUnmounted(() => {
    manuallyClosed = true
    stopHeartbeat()
    if (ws) {
      ws.close()
      ws = null
    }
  })

  return {
    connectionState,
    statusText,
    errorMessage,
    currentPlatform,
    currentRoomId,
    roomInfo,
    messages,
    recentRooms,
    stats,
    isConnected,
    isConnecting,
    connectRoom,
    disconnectRoom,
    clearMessages,
  }
}
