<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  Search,
  X,
  Sun,
  Moon,
  Radio,
  GripVertical,
  MessageSquare,
  Sparkles,
  Gift,
  LogIn,
  Bell,
  EyeOff,
} from 'lucide-vue-next'
import type { ConnectionState, LivePlatform, RoomInfo } from '@live-danmu/shared'
import type { ThemeMode } from '../composables/useTheme'
import {
  ALL_CHANNEL_TYPES,
  type DanmuChannelType,
  type DanmuSettings,
} from '../composables/useDanmuSettings'
import { useDragChannel } from '../composables/useDragChannel'

const props = defineProps<{
  searchQuery: string
  filteredCount: number
  theme: ThemeMode
  platform: LivePlatform
  roomId: string
  roomInfo: RoomInfo | null
  connectionState: ConnectionState
  settings: DanmuSettings
}>()

const emit = defineEmits<{
  'update:searchQuery': [value: string]
  'toggle-theme': []
  'open-sidebar': []
  'remove-from-panes': [channel: DanmuChannelType]
  'move-to-pane': [channel: DanmuChannelType, paneIndex: number]
  'move-to-new-pane': [channel: DanmuChannelType]
}>()

const { draggingChannel, draggingFromPaneIndex, startDrag, endDrag } = useDragChannel()
const isDragOverPool = ref(false)
const activeTopChip = ref<DanmuChannelType | null>(null)

const activePanes = computed(() => props.settings.panes.slice(0, props.settings.paneCount))

function getPaneTitle(index: number): string {
  if (props.settings.paneCount === 2) return index === 0 ? '上栏' : '下栏'
  if (props.settings.paneCount === 3) return ['上栏', '中栏', '下栏'][index] || `第 ${index + 1} 栏`
  return '主栏'
}

function toggleTopChip(ch: DanmuChannelType) {
  activeTopChip.value = activeTopChip.value === ch ? null : ch
}

function closeTopMenu() {
  activeTopChip.value = null
}

onMounted(() => {
  window.addEventListener('click', closeTopMenu)
})

onUnmounted(() => {
  window.removeEventListener('click', closeTopMenu)
})

const unassignedChannels = computed(() => {
  const used = new Set<DanmuChannelType>()
  const activePanes = props.settings.panes.slice(0, props.settings.paneCount)
  for (const pane of activePanes) {
    for (const t of pane.types) used.add(t)
  }
  return ALL_CHANNEL_TYPES.filter((item) => !used.has(item.type))
})

const showPoolDropHint = computed(
  () => draggingChannel.value !== null && draggingFromPaneIndex.value !== null
)

function onDragStart(channel: DanmuChannelType, event: DragEvent) {
  startDrag(channel, null)
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', channel)
  }
}

function onDropToTopPool(event: DragEvent) {
  event.preventDefault()
  isDragOverPool.value = false
  const transferred = event.dataTransfer?.getData('text/plain') as DanmuChannelType | undefined
  const ch = transferred || draggingChannel.value
  if (ch && ALL_CHANNEL_TYPES.some((item) => item.type === ch)) {
    emit('remove-from-panes', ch)
  }
  endDrag()
}
</script>

<template>
  <header class="toolbar" aria-label="顶部工具栏与模块拖放区">
    <div class="toolbar-left">
      <button
        type="button"
        class="room-trigger-btn"
        data-tour="room-trigger"
        aria-label="打开房间连接与统计面板"
        title="点击切换房间或查看本场统计"
        @click="emit('open-sidebar')"
      >
        <Radio :size="15" class="trigger-icon" aria-hidden="true" />
        <span class="mini-dot" :class="`state-${connectionState}`" aria-hidden="true" />
        <span v-if="roomId" class="trigger-platform" :class="`pf-${platform}`">
          {{ platform === 'bilibili' ? 'B站' : platform === 'huya' ? '虎牙' : '斗鱼' }}
        </span>
        <span class="tabular-nums">{{ roomId || '选择房间' }}</span>
        <span v-if="roomInfo?.ownerName" class="trigger-owner">· {{ roomInfo.ownerName }}</span>
      </button>

      <!-- Top Bar Module Pool: only shows unassigned modules, or drop target when dragging from below -->
      <div
        v-if="unassignedChannels.length > 0 || showPoolDropHint"
        class="top-module-pool"
        data-tour="top-pool"
        :class="{
          'is-drop-ready': showPoolDropHint,
          'is-drag-over': isDragOverPool,
        }"
        aria-label="未显示消息模块，可向下拖入分栏"
        @dragover.prevent="isDragOverPool = true"
        @dragleave="isDragOverPool = false"
        @drop="onDropToTopPool"
      >
        <div
          v-for="item in unassignedChannels"
          :key="item.type"
          class="chip-anchor"
        >
          <button
            type="button"
            class="module-chip"
            :class="`chip-${item.type}`"
            draggable="true"
            :title="`按住向下拖入分栏或点击选择放入位置`"
            @dragstart="activeTopChip = null; onDragStart(item.type, $event)"
            @dragend="endDrag"
            @click.stop="toggleTopChip(item.type)"
          >
            <GripVertical :size="12" class="grip-icon" aria-hidden="true" />
            <MessageSquare v-if="item.type === 'chat'" :size="13" aria-hidden="true" />
            <Sparkles v-else-if="item.type === 'superchat'" :size="13" aria-hidden="true" />
            <Gift v-else-if="item.type === 'gift'" :size="13" aria-hidden="true" />
            <LogIn v-else-if="item.type === 'enter'" :size="13" aria-hidden="true" />
            <Bell v-else :size="13" aria-hidden="true" />
            <span>{{ item.label }}</span>
          </button>

          <Transition name="popover-fade">
            <div v-if="activeTopChip === item.type" class="chip-popover" role="menu" @click.stop>
              <button
                v-for="(pane, idx) in activePanes"
                :key="pane.id"
                type="button"
                class="popover-item"
                role="menuitem"
                @click="emit('move-to-pane', item.type, idx); activeTopChip = null"
              >
                放入{{ getPaneTitle(idx) }}
              </button>
              <button
                v-if="settings.paneCount < 3"
                type="button"
                class="popover-item"
                role="menuitem"
                @click="emit('move-to-new-pane', item.type); activeTopChip = null"
              >
                新建第 {{ settings.paneCount + 1 }} 栏并放入
              </button>
            </div>
          </Transition>
        </div>

        <span v-if="showPoolDropHint" class="pool-drop-hint">
          <EyeOff :size="13" aria-hidden="true" />
          <span>拖回此处隐藏</span>
        </span>
      </div>
    </div>

    <div class="toolbar-actions" data-tour="toolbar-actions">
      <div class="search-box">
        <Search :size="15" class="search-icon" aria-hidden="true" />
        <input
          :value="searchQuery"
          type="text"
          placeholder="搜索昵称或内容..."
          aria-label="搜索昵称或弹幕内容"
          class="search-input"
          @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
        />
        <Transition name="fade-scale">
          <button
            v-if="searchQuery"
            type="button"
            class="clear-search-btn"
            aria-label="清空搜索"
            @click="emit('update:searchQuery', '')"
          >
            <X :size="14" aria-hidden="true" />
          </button>
        </Transition>
      </div>

      <span class="count-badge tabular-nums" title="当前显示条数">
        {{ filteredCount }} 条
      </span>

      <button
        type="button"
        class="icon-action-btn"
        :aria-label="theme === 'dark' ? '切换到浅色模式' : '切换到深色模式'"
        :title="theme === 'dark' ? '切换到浅色模式' : '切换到深色模式'"
        @click="emit('toggle-theme')"
      >
        <Sun v-if="theme === 'dark'" :size="16" aria-hidden="true" />
        <Moon v-else :size="16" aria-hidden="true" />
      </button>
    </div>
  </header>
</template>

<style scoped>
.toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 20px;
  background-color: var(--color-toolbar-bg);
  border-bottom: 1px solid var(--color-border-subtle);
  backdrop-filter: blur(8px);
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  min-height: 38px;
}

.room-trigger-btn {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 36px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-card);
  color: var(--color-foreground);
  font-size: 13px;
  font-weight: 600;
  transition:
    background-color var(--transition-fast),
    border-color var(--transition-fast),
    transform var(--transition-fast);
}

.room-trigger-btn:hover {
  background-color: var(--color-card-elevated);
  border-color: var(--color-border);
}

.room-trigger-btn:active {
  transform: scale(0.97);
}

.trigger-icon {
  color: var(--color-primary);
}

.trigger-platform {
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 700;
}

.trigger-platform.pf-douyu {
  background-color: rgba(249, 115, 22, 0.18);
  color: #fb923c;
}

.trigger-platform.pf-bilibili {
  background-color: rgba(236, 72, 153, 0.18);
  color: #f472b6;
}

.trigger-platform.pf-huya {
  background-color: rgba(14, 165, 233, 0.18);
  color: #38bdf8;
}

.trigger-owner {
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 500;
  color: var(--color-muted-foreground);
}

.mini-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background-color: #64748b;
}

.mini-dot.state-connected {
  background-color: var(--color-accent);
}

.mini-dot.state-connecting,
.mini-dot.state-reconnecting {
  background-color: var(--color-warning);
}

.mini-dot.state-error {
  background-color: var(--color-destructive);
}

.top-module-pool {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 4px 8px;
  border-radius: var(--radius-md);
  border: 1px dashed transparent;
  transition:
    border-color var(--transition-fast),
    background-color var(--transition-fast),
    transform var(--transition-fast);
}

.top-module-pool.is-drop-ready {
  border-color: var(--color-border);
  background-color: rgba(99, 102, 241, 0.06);
}

.top-module-pool.is-drag-over {
  border-color: var(--color-ring);
  background-color: rgba(99, 102, 241, 0.14);
  transform: scale(1.02);
}

.pool-drop-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 6px;
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.module-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px 5px 6px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  cursor: grab;
  user-select: none;
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-card);
  color: var(--color-foreground);
  transition:
    transform var(--transition-fast),
    box-shadow var(--transition-fast),
    border-color var(--transition-fast);
}

.module-chip:hover {
  transform: translateY(-1px);
  border-color: var(--color-border);
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.16);
}

.module-chip:active {
  cursor: grabbing;
  transform: scale(0.95);
}

.chip-chat {
  background-color: rgba(56, 189, 248, 0.14);
  border-color: rgba(56, 189, 248, 0.35);
  color: var(--color-level-text);
}

.chip-superchat {
  background-color: rgba(168, 85, 247, 0.16);
  border-color: rgba(168, 85, 247, 0.4);
  color: #c084fc;
}

.chip-gift {
  background-color: var(--color-gift-hits-bg);
  border-color: rgba(245, 158, 11, 0.4);
  color: var(--color-gift-name);
}

.chip-enter {
  background-color: var(--color-live-bg);
  border-color: rgba(34, 197, 94, 0.35);
  color: var(--color-live-text);
}

.chip-notice {
  background-color: rgba(129, 140, 248, 0.16);
  border-color: rgba(129, 140, 248, 0.38);
  color: var(--color-foreground);
}

.grip-icon {
  opacity: 0.65;
}

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  justify-content: flex-end;
  min-width: 220px;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1;
  max-width: 260px;
  min-width: 150px;
}

.search-icon {
  position: absolute;
  left: 11px;
  color: var(--color-muted-foreground);
  pointer-events: none;
}

.search-input {
  width: 100%;
  height: 36px;
  padding: 0 30px 0 32px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-card);
  color: var(--color-foreground);
  font-size: 13px;
  transition: border-color var(--transition-fast);
}

.search-input:focus {
  border-color: var(--color-ring);
  outline: none;
}

.clear-search-btn {
  position: absolute;
  right: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: var(--color-muted-foreground);
  transition: background-color var(--transition-fast), color var(--transition-fast);
}

.clear-search-btn:hover {
  color: var(--color-foreground);
  background-color: var(--color-muted);
}

.count-badge {
  font-size: 12px;
  color: var(--color-muted-foreground);
  padding: 0 6px;
  white-space: nowrap;
}

.icon-action-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-card);
  color: var(--color-foreground);
  transition:
    background-color var(--transition-fast),
    border-color var(--transition-fast),
    transform var(--transition-fast);
  flex-shrink: 0;
}

.icon-action-btn:hover {
  background-color: var(--color-card-elevated);
  border-color: var(--color-border);
}

.icon-action-btn:active {
  transform: scale(0.96);
}

.fade-scale-enter-active,
.fade-scale-leave-active {
  transition:
    opacity 180ms var(--ease-smooth),
    transform 180ms var(--ease-smooth);
}

.fade-scale-enter-from,
.fade-scale-leave-to {
  opacity: 0;
  transform: scale(0.75);
}

.chip-anchor {
  position: relative;
}

.chip-popover {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 60;
  min-width: 148px;
  padding: 4px;
  border-radius: var(--radius-md);
  background-color: var(--color-card);
  border: 1px solid var(--color-border);
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.32);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.popover-item {
  width: 100%;
  text-align: left;
  padding: 7px 10px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-foreground);
  font-size: 12px;
  font-weight: 500;
  transition: background-color var(--transition-fast);
}

.popover-item:hover {
  background-color: var(--color-card-elevated);
}

.popover-fade-enter-active,
.popover-fade-leave-active {
  transition: opacity 180ms var(--ease-smooth), transform 180ms var(--ease-smooth);
}

.popover-fade-enter-from,
.popover-fade-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.96);
}

@media (max-width: 768px) {
  .toolbar {
    padding: 10px 14px;
    gap: 8px;
  }

  .toolbar-left {
    width: 100%;
  }

  .toolbar-actions {
    width: 100%;
    min-width: 0;
  }

  .search-box {
    max-width: none;
  }
}

@media (max-width: 480px) {
  .trigger-owner {
    max-width: 76px;
  }
}
</style>
