export type LivePlatform = 'douyu' | 'bilibili' | 'huya'

export type DanmuMessageType =
  | 'chat'
  | 'gift'
  | 'enter'
  | 'rankup'
  | 'ban'
  | 'badgeup'
  | 'superchat'
  | 'system'

export interface DanmuUser {
  uid: string
  nickname: string
  level: number
  badgeName?: string
  badgeLevel?: number
  badgeRoomId?: string
}

export interface DanmuGift {
  id: string
  name: string
  count: number
  hits: number
  price?: number
  icon?: string
}

export interface DanmuMessage {
  id: string
  platform: LivePlatform
  type: DanmuMessageType
  timestamp: number
  roomId: string
  user?: DanmuUser
  content?: string
  emotes?: Record<string, string>
  bigEmoteUrl?: string
  gift?: DanmuGift
  meta?: {
    prevLevel?: number
    newLevel?: number
  }
}

export interface RoomInfo {
  platform: LivePlatform
  roomId: string
  roomName: string
  ownerName: string
  avatar?: string
  roomThumb?: string
  isLive: boolean
  hot?: number
  cateName?: string
}

export type ConnectionState =
  | 'disconnected'
  | 'connecting'
  | 'connected'
  | 'reconnecting'
  | 'error'

export type ClientCommand =
  | { action: 'subscribe'; platform: LivePlatform; roomId: string }
  | { action: 'unsubscribe' }
  | { action: 'ping' }

export type ServerPushEvent =
  | {
      event: 'status'
      state: ConnectionState
      platform?: LivePlatform
      roomId?: string
      message?: string
    }
  | { event: 'room'; data: RoomInfo }
  | { event: 'danmu'; data: DanmuMessage }
  | { event: 'error'; message: string }
  | { event: 'pong' }
