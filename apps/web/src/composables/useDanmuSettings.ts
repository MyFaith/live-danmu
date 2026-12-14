import { ref, watchEffect } from 'vue'

export type DanmuDensity = 'compact' | 'normal' | 'relaxed'
export type DanmuChannelType = 'chat' | 'superchat' | 'gift' | 'enter' | 'notice'

export interface PaneConfig {
  id: string
  types: DanmuChannelType[]
  heightRatio: number
}

export interface DanmuSettings {
  fontSize: number
  density: DanmuDensity
  cardOpacity: number
  showTimestamp: boolean
  showBadge: boolean
  showLevel: boolean
  showGiftIcon: boolean
  maxMessages: number
  paneCount: 1 | 2 | 3
  panes: PaneConfig[]
}

const SETTINGS_KEY = 'live_danmu_settings_v4'

export const ALL_CHANNEL_TYPES: {
  type: DanmuChannelType
  label: string
  desc: string
}[] = [
  { type: 'chat', label: '弹幕', desc: '普通弹幕消息' },
  { type: 'superchat', label: '醒目留言', desc: 'B站 SC 与超级弹幕' },
  { type: 'gift', label: '礼物', desc: '礼物赠送与连击' },
  { type: 'enter', label: '进场', desc: '观众进入直播间' },
  { type: 'notice', label: '通知', desc: '等级/粉丝牌升级与禁言' },
]

function createDefaultPanes(): PaneConfig[] {
  return [
    { id: 'pane-1', types: [], heightRatio: 100 },
    { id: 'pane-2', types: [], heightRatio: 50 },
    { id: 'pane-3', types: [], heightRatio: 50 },
  ]
}

export const DEFAULT_DANMU_SETTINGS: DanmuSettings = {
  fontSize: 14,
  density: 'normal',
  cardOpacity: 75,
  showTimestamp: true,
  showBadge: true,
  showLevel: true,
  showGiftIcon: true,
  maxMessages: 500,
  paneCount: 1,
  panes: createDefaultPanes(),
}

function normalizePanes(rawPanes: unknown): PaneConfig[] {
  const defaults = createDefaultPanes()
  if (!Array.isArray(rawPanes) || rawPanes.length < 3) return defaults
  const validTypes = new Set<DanmuChannelType>(['chat', 'superchat', 'gift', 'enter', 'notice'])
  return defaults.map((def, idx) => {
    const candidate = rawPanes[idx] as Partial<PaneConfig> | undefined
    if (!candidate || typeof candidate !== 'object') return def
    const types = Array.isArray(candidate.types)
      ? candidate.types.filter((t): t is DanmuChannelType => validTypes.has(t as DanmuChannelType))
      : def.types
    const ratio =
      typeof candidate.heightRatio === 'number' && candidate.heightRatio >= 10 && candidate.heightRatio <= 80
        ? candidate.heightRatio
        : def.heightRatio
    return {
      id: def.id,
      types: Array.from(new Set(types)),
      heightRatio: ratio,
    }
  })
}

function loadSettings(): DanmuSettings {
  try {
    const raw = localStorage.getItem(SETTINGS_KEY)
    if (!raw) {
      return {
        ...DEFAULT_DANMU_SETTINGS,
        panes: createDefaultPanes(),
      }
    }
    const parsed = JSON.parse(raw) as Partial<DanmuSettings>
    return {
      fontSize:
        typeof parsed.fontSize === 'number' && parsed.fontSize >= 12 && parsed.fontSize <= 24
          ? parsed.fontSize
          : DEFAULT_DANMU_SETTINGS.fontSize,
      density:
        parsed.density === 'compact' || parsed.density === 'normal' || parsed.density === 'relaxed'
          ? parsed.density
          : DEFAULT_DANMU_SETTINGS.density,
      cardOpacity:
        typeof parsed.cardOpacity === 'number' &&
        parsed.cardOpacity >= 20 &&
        parsed.cardOpacity <= 100
          ? parsed.cardOpacity
          : DEFAULT_DANMU_SETTINGS.cardOpacity,
      showTimestamp:
        typeof parsed.showTimestamp === 'boolean'
          ? parsed.showTimestamp
          : DEFAULT_DANMU_SETTINGS.showTimestamp,
      showBadge:
        typeof parsed.showBadge === 'boolean'
          ? parsed.showBadge
          : DEFAULT_DANMU_SETTINGS.showBadge,
      showLevel:
        typeof parsed.showLevel === 'boolean'
          ? parsed.showLevel
          : DEFAULT_DANMU_SETTINGS.showLevel,
      showGiftIcon:
        typeof parsed.showGiftIcon === 'boolean'
          ? parsed.showGiftIcon
          : DEFAULT_DANMU_SETTINGS.showGiftIcon,
      maxMessages:
        typeof parsed.maxMessages === 'number' &&
        [100, 300, 500, 1000].includes(parsed.maxMessages)
          ? parsed.maxMessages
          : DEFAULT_DANMU_SETTINGS.maxMessages,
      paneCount:
        parsed.paneCount === 1 || parsed.paneCount === 2 || parsed.paneCount === 3
          ? parsed.paneCount
          : DEFAULT_DANMU_SETTINGS.paneCount,
      panes: normalizePanes(parsed.panes),
    }
  } catch {
    return {
      ...DEFAULT_DANMU_SETTINGS,
      panes: createDefaultPanes(),
    }
  }
}

const settings = ref<DanmuSettings>(loadSettings())

watchEffect(() => {
  try {
    localStorage.setItem(SETTINGS_KEY, JSON.stringify(settings.value))
  } catch {
    // ignore storage errors
  }
})

export function useDanmuSettings() {
  function resetSettings() {
    settings.value = {
      ...DEFAULT_DANMU_SETTINGS,
      panes: createDefaultPanes(),
    }
  }

  function rebalanceActivePanes() {
    const count = settings.value.paneCount
    const evenRatio = Math.round(100 / count)
    for (let i = 0; i < count; i++) {
      settings.value.panes[i].heightRatio = evenRatio
    }
  }

  function pruneEmptyActivePanes(protectedIndex?: number) {
    let changed = false
    let count = settings.value.paneCount
    let i = 0
    while (i < count && count > 1) {
      if (i !== protectedIndex && settings.value.panes[i].types.length === 0) {
        // Shift subsequent active panes up
        for (let j = i; j < count - 1; j++) {
          settings.value.panes[j].types = [...settings.value.panes[j + 1].types]
        }
        settings.value.panes[count - 1].types = []
        count -= 1
        settings.value.paneCount = count as 1 | 2 | 3
        if (protectedIndex !== undefined && protectedIndex > i) {
          protectedIndex -= 1
        }
        changed = true
      } else {
        i += 1
      }
    }
    if (changed) {
      rebalanceActivePanes()
    }
  }

  function moveChannelToPane(channel: DanmuChannelType, targetPaneIndex: number) {
    const activeCount = settings.value.paneCount
    if (targetPaneIndex < 0 || targetPaneIndex >= activeCount) return

    for (let i = 0; i < settings.value.panes.length; i++) {
      settings.value.panes[i].types = settings.value.panes[i].types.filter((t) => t !== channel)
    }
    if (!settings.value.panes[targetPaneIndex].types.includes(channel)) {
      settings.value.panes[targetPaneIndex].types.push(channel)
    }
    pruneEmptyActivePanes(targetPaneIndex)
  }

  function moveChannelToNewPane(channel: DanmuChannelType) {
    if (settings.value.paneCount >= 3) return
    // Remove from current pane first
    for (let i = 0; i < settings.value.panes.length; i++) {
      settings.value.panes[i].types = settings.value.panes[i].types.filter((t) => t !== channel)
    }
    // Prune if removing made an existing pane empty before appending new pane
    pruneEmptyActivePanes()

    if (settings.value.paneCount >= 3) return
    const nextIndex = settings.value.paneCount
    settings.value.paneCount = (nextIndex + 1) as 1 | 2 | 3
    settings.value.panes[nextIndex].types = [channel]
    rebalanceActivePanes()
  }

  function removeChannelFromPanes(channel: DanmuChannelType) {
    for (let i = 0; i < settings.value.panes.length; i++) {
      settings.value.panes[i].types = settings.value.panes[i].types.filter((t) => t !== channel)
    }
    pruneEmptyActivePanes()
  }

  function removePane(paneIndex: number) {
    if (settings.value.paneCount <= 1 || paneIndex < 0 || paneIndex >= settings.value.paneCount) {
      return
    }
    const removedTypes = [...settings.value.panes[paneIndex].types]
    // Shift remaining active panes up
    for (let i = paneIndex; i < settings.value.paneCount - 1; i++) {
      settings.value.panes[i].types = [...settings.value.panes[i + 1].types]
    }
    settings.value.paneCount = (settings.value.paneCount - 1) as 1 | 2 | 3
    // Merge removed types back to the first pane so no messages are silently lost
    for (const t of removedTypes) {
      if (!settings.value.panes[0].types.includes(t)) {
        settings.value.panes[0].types.push(t)
      }
    }
    const evenRatio = Math.round(100 / settings.value.paneCount)
    for (let i = 0; i < settings.value.paneCount; i++) {
      settings.value.panes[i].heightRatio = evenRatio
    }
  }

  function updatePaneRatios(paneIndexA: number, ratioA: number, paneIndexB: number, ratioB: number) {
    if (settings.value.panes[paneIndexA] && settings.value.panes[paneIndexB]) {
      settings.value.panes[paneIndexA].heightRatio = ratioA
      settings.value.panes[paneIndexB].heightRatio = ratioB
    }
  }

  return {
    settings,
    resetSettings,
    moveChannelToPane,
    moveChannelToNewPane,
    removeChannelFromPanes,
    removePane,
    updatePaneRatios,
  }
}
