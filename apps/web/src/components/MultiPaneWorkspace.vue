<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { ConnectionState, DanmuMessage } from '@live-danmu/shared'
import {
  GripVertical,
  MessageSquare,
  Sparkles,
  Gift,
  LogIn,
  Bell,
  Plus,
} from 'lucide-vue-next'
import {
  ALL_CHANNEL_TYPES,
  type DanmuChannelType,
  type DanmuSettings,
} from '../composables/useDanmuSettings'
import { useDragChannel } from '../composables/useDragChannel'
import DanmuFeed from './DanmuFeed.vue'

const props = defineProps<{
  messages: DanmuMessage[]
  connectionState: ConnectionState
  settings: DanmuSettings
}>()

const emit = defineEmits<{
  'update-ratios': [indexA: number, ratioA: number, indexB: number, ratioB: number]
  'move-to-pane': [channel: DanmuChannelType, paneIndex: number]
  'move-to-new-pane': [channel: DanmuChannelType]
  'remove-from-panes': [channel: DanmuChannelType]
  'open-room-panel': []
}>()

const { draggingChannel, draggingFromPaneIndex, startDrag, endDrag } = useDragChannel()

const containerRef = ref<HTMLElement | null>(null)
const draggingSplitterIndex = ref<number | null>(null)
const dragOverPaneIndex = ref<number | null>(null)
const dragOverNewPane = ref(false)
const activeChipMenu = ref<{ channel: DanmuChannelType; paneIndex: number } | null>(null)

const channelLabelMap = Object.fromEntries(
  ALL_CHANNEL_TYPES.map((item) => [item.type, item.label])
) as Record<DanmuChannelType, string>

const activePanes = computed(() => props.settings.panes.slice(0, props.settings.paneCount))

const totalRatio = computed(() =>
  activePanes.value.reduce((sum, p) => sum + (p.heightRatio || 1), 0)
)

const canShowBottomNewPaneDrop = computed(() => {
  if (!draggingChannel.value) return false
  if (props.settings.paneCount >= 3) return false
  // If dragging from an existing pane that only has 1 item, moving it out removes that pane (no net gain)
  const fromIdx = draggingFromPaneIndex.value
  if (fromIdx !== null) {
    const sourcePane = activePanes.value[fromIdx]
    if (sourcePane && sourcePane.types.length <= 1) {
      return false
    }
  }
  return true
})

function getPaneFlexBasis(ratio: number): string {
  const pct = totalRatio.value > 0 ? (ratio / totalRatio.value) * 100 : 100
  return `${pct.toFixed(2)}%`
}

function getPaneTitle(index: number): string {
  if (props.settings.paneCount === 2) return index === 0 ? '上栏' : '下栏'
  if (props.settings.paneCount === 3) return ['上栏', '中栏', '下栏'][index] || `第 ${index + 1} 栏`
  return '主栏'
}

function filterMessagesForPane(types: DanmuChannelType[]): DanmuMessage[] {
  if (types.length === 0) return []
  const allow = new Set(types)
  return props.messages.filter((msg) => {
    if (msg.type === 'chat') return allow.has('chat')
    if (msg.type === 'superchat') return allow.has('superchat')
    if (msg.type === 'gift') return allow.has('gift')
    if (msg.type === 'enter') return allow.has('enter')
    return allow.has('notice')
  })
}

function onChipDragStart(channel: DanmuChannelType, fromPaneIdx: number, event: DragEvent) {
  activeChipMenu.value = null
  startDrag(channel, fromPaneIdx)
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', channel)
  }
}

function toggleChipMenu(channel: DanmuChannelType, paneIndex: number) {
  if (
    activeChipMenu.value?.channel === channel &&
    activeChipMenu.value?.paneIndex === paneIndex
  ) {
    activeChipMenu.value = null
  } else {
    activeChipMenu.value = { channel, paneIndex }
  }
}

function canSplitChannelFromPane(paneIndex: number): boolean {
  if (props.settings.paneCount >= 3) return false
  const sourcePane = activePanes.value[paneIndex]
  return Boolean(sourcePane && sourcePane.types.length > 1)
}

function extractChannel(event: DragEvent): DanmuChannelType | null {
  const transferred = event.dataTransfer?.getData('text/plain') as DanmuChannelType | undefined
  const ch = transferred || draggingChannel.value
  if (ch && ch in channelLabelMap) return ch
  return null
}

function onDropToPane(paneIndex: number, event: DragEvent) {
  event.preventDefault()
  dragOverPaneIndex.value = null
  const ch = extractChannel(event)
  if (ch) {
    emit('move-to-pane', ch, paneIndex)
  }
  endDrag()
}

function onDropToNewPane(event: DragEvent) {
  event.preventDefault()
  dragOverNewPane.value = false
  const ch = extractChannel(event)
  if (ch) {
    emit('move-to-new-pane', ch)
  }
  endDrag()
}

function startResize(splitterIdx: number, startEvent: PointerEvent) {
  startEvent.preventDefault()
  const container = containerRef.value
  if (!container) return

  const containerHeight = container.getBoundingClientRect().height
  if (containerHeight <= 0) return

  draggingSplitterIndex.value = splitterIdx
  const startY = startEvent.clientY
  const paneA = activePanes.value[splitterIdx]
  const paneB = activePanes.value[splitterIdx + 1]
  if (!paneA || !paneB) return

  const initialRatioA = paneA.heightRatio
  const initialRatioB = paneB.heightRatio
  const combinedRatio = initialRatioA + initialRatioB
  const total = totalRatio.value

  const onPointerMove = (moveEvent: PointerEvent) => {
    const deltaY = moveEvent.clientY - startY
    const deltaRatio = (deltaY / containerHeight) * total
    const minRatio = Math.max(12, total * 0.15)
    let nextA = initialRatioA + deltaRatio
    nextA = Math.max(minRatio, Math.min(combinedRatio - minRatio, nextA))
    const nextB = combinedRatio - nextA
    emit('update-ratios', splitterIdx, nextA, splitterIdx + 1, nextB)
  }

  const onPointerUp = () => {
    draggingSplitterIndex.value = null
    window.removeEventListener('pointermove', onPointerMove)
    window.removeEventListener('pointerup', onPointerUp)
    window.removeEventListener('pointercancel', onPointerUp)
  }

  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', onPointerUp)
  window.addEventListener('pointercancel', onPointerUp)
}

function closeMenus() {
  activeChipMenu.value = null
}

onMounted(() => {
  window.addEventListener('click', closeMenus)
})

onUnmounted(() => {
  window.removeEventListener('click', closeMenus)
})
</script>

<template>
  <div ref="containerRef" class="multi-pane-workspace">
    <template v-for="(pane, idx) in activePanes" :key="pane.id">
      <section
        class="workspace-pane"
        :class="{
          'is-drop-ready': draggingChannel !== null && draggingFromPaneIndex !== idx,
          'is-drag-over': dragOverPaneIndex === idx,
        }"
        :style="{ flexBasis: getPaneFlexBasis(pane.heightRatio) }"
        :aria-label="getPaneTitle(idx)"
        @dragover.prevent="dragOverPaneIndex = idx"
        @dragleave="dragOverPaneIndex === idx && (dragOverPaneIndex = null)"
        @drop="onDropToPane(idx, $event)"
      >
        <div class="pane-bar" :data-tour="idx === 0 ? 'pane-bar' : undefined">
          <div class="pane-bar-left">
            <span class="pane-bar-title">{{ getPaneTitle(idx) }}</span>
            <div class="pane-chips">
              <div
                v-for="ch in pane.types"
                :key="ch"
                class="chip-anchor"
              >
                <button
                  type="button"
                  class="module-chip"
                  :class="`chip-${ch}`"
                  draggable="true"
                  :title="`拖动或点击调整${channelLabelMap[ch]}`"
                  @dragstart="onChipDragStart(ch, idx, $event)"
                  @dragend="endDrag"
                  @click.stop="toggleChipMenu(ch, idx)"
                >
                  <GripVertical :size="12" class="grip-icon" aria-hidden="true" />
                  <MessageSquare v-if="ch === 'chat'" :size="12" aria-hidden="true" />
                  <Sparkles v-else-if="ch === 'superchat'" :size="12" aria-hidden="true" />
                  <Gift v-else-if="ch === 'gift'" :size="12" aria-hidden="true" />
                  <LogIn v-else-if="ch === 'enter'" :size="12" aria-hidden="true" />
                  <Bell v-else :size="12" aria-hidden="true" />
                  <span>{{ channelLabelMap[ch] }}</span>
                </button>

                <Transition name="popover-fade">
                  <div
                    v-if="activeChipMenu?.channel === ch && activeChipMenu?.paneIndex === idx"
                    class="chip-popover"
                    role="menu"
                    @click.stop
                  >
                    <button
                      v-for="(targetPane, targetIdx) in activePanes"
                      :key="targetPane.id"
                      v-show="targetIdx !== idx"
                      type="button"
                      class="popover-item"
                      role="menuitem"
                      @click="emit('move-to-pane', ch, targetIdx); activeChipMenu = null"
                    >
                      移至{{ getPaneTitle(targetIdx) }}
                    </button>
                    <button
                      v-if="canSplitChannelFromPane(idx)"
                      type="button"
                      class="popover-item"
                      role="menuitem"
                      @click="emit('move-to-new-pane', ch); activeChipMenu = null"
                    >
                      拆分为第 {{ settings.paneCount + 1 }} 栏
                    </button>
                    <button
                      type="button"
                      class="popover-item danger"
                      role="menuitem"
                      @click="emit('remove-from-panes', ch); activeChipMenu = null"
                    >
                      隐藏到顶部
                    </button>
                  </div>
                </Transition>
              </div>
              <span v-if="pane.types.length === 0" class="pane-bar-empty">
                从顶部拖入或点击模块添加到此栏
              </span>
            </div>
          </div>
          <span class="pane-bar-count tabular-nums">
            {{ filterMessagesForPane(pane.types).length }} 条
          </span>
        </div>

        <DanmuFeed
          :messages="filterMessagesForPane(pane.types)"
          :connection-state="connectionState"
          :settings="settings"
          :has-modules="pane.types.length > 0"
          @open-room-panel="emit('open-room-panel')"
        />
      </section>

      <div
        v-if="idx < activePanes.length - 1"
        class="pane-splitter"
        :class="{ active: draggingSplitterIndex === idx }"
        role="separator"
        aria-orientation="horizontal"
        aria-label="拖动调整上下栏高度"
        @pointerdown="startResize(idx, $event)"
      >
        <span class="splitter-handle" aria-hidden="true" />
      </div>
    </template>

    <!-- Bottom Drop Zone to Create a New Pane -->
    <Transition name="bottom-drop">
      <div
        v-if="canShowBottomNewPaneDrop"
        class="bottom-new-pane-zone"
        :class="{ 'is-drag-over': dragOverNewPane }"
        @dragover.prevent="dragOverNewPane = true"
        @dragleave="dragOverNewPane = false"
        @drop="onDropToNewPane"
      >
        <Plus :size="16" aria-hidden="true" />
        <span>拖入此处，在最底部新增第 {{ settings.paneCount + 1 }} 栏</span>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.multi-pane-workspace {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  position: relative;
}

.workspace-pane {
  flex-grow: 1;
  flex-shrink: 1;
  min-height: 90px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 2px solid transparent;
  transition:
    flex-basis 260ms var(--ease-smooth),
    border-color var(--transition-fast),
    background-color var(--transition-fast);
}

.workspace-pane.is-drop-ready {
  border-color: rgba(99, 102, 241, 0.22);
}

.workspace-pane.is-drag-over {
  border-color: var(--color-ring);
  background-color: rgba(99, 102, 241, 0.06);
}

.pane-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 6px 20px;
  background-color: var(--color-card);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: 12px;
  flex-shrink: 0;
}

.pane-bar-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex-wrap: wrap;
}

.pane-bar-title {
  font-weight: 700;
  color: var(--color-muted-foreground);
  font-size: 11px;
  white-space: nowrap;
}

.pane-chips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.module-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px 3px 5px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  cursor: grab;
  user-select: none;
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-muted);
  color: var(--color-foreground);
  transition:
    transform var(--transition-fast),
    box-shadow var(--transition-fast),
    border-color var(--transition-fast);
}

.module-chip:hover {
  transform: translateY(-1px);
  border-color: var(--color-border);
  box-shadow: 0 3px 10px rgba(0, 0, 0, 0.16);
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

.pane-bar-empty {
  color: var(--color-muted-foreground);
  font-size: 12px;
}

.pane-bar-count {
  color: var(--color-muted-foreground);
  font-size: 11px;
  white-space: nowrap;
}

.pane-splitter {
  height: 12px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: row-resize;
  touch-action: none;
  background-color: var(--color-background);
  border-top: 1px solid var(--color-border-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  transition: background-color var(--transition-fast);
}

.pane-splitter:hover,
.pane-splitter.active {
  background-color: var(--color-card-elevated);
}

.splitter-handle {
  width: 42px;
  height: 3px;
  border-radius: 999px;
  background-color: var(--color-muted-foreground);
  opacity: 0.45;
  transition:
    width var(--transition-fast),
    opacity var(--transition-fast),
    background-color var(--transition-fast);
}

.pane-splitter:hover .splitter-handle,
.pane-splitter.active .splitter-handle {
  width: 68px;
  opacity: 1;
  background-color: var(--color-primary);
}

.bottom-new-pane-zone {
  height: 64px;
  flex-shrink: 0;
  margin: 8px 16px 14px;
  border-radius: var(--radius-lg);
  border: 2px dashed var(--color-border);
  background-color: rgba(99, 102, 241, 0.08);
  color: var(--color-foreground);
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  transition:
    border-color var(--transition-fast),
    background-color var(--transition-fast),
    transform var(--transition-fast);
}

.bottom-new-pane-zone.is-drag-over {
  border-color: var(--color-ring);
  background-color: rgba(99, 102, 241, 0.2);
  transform: scale(1.01);
}

.bottom-drop-enter-active,
.bottom-drop-leave-active {
  transition:
    opacity 240ms var(--ease-smooth),
    transform 240ms var(--ease-smooth),
    height 240ms var(--ease-smooth),
    margin 240ms var(--ease-smooth);
}

.bottom-drop-enter-from,
.bottom-drop-leave-to {
  opacity: 0;
  height: 0;
  margin-top: 0;
  margin-bottom: 0;
  transform: translateY(10px);
}

.chip-anchor {
  position: relative;
}

.chip-popover {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 60;
  min-width: 132px;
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

.popover-item.danger {
  color: var(--color-danger-text);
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

@media (max-width: 640px) {
  .pane-bar {
    padding: 6px 12px;
  }

  .pane-splitter {
    height: 16px;
  }
}
</style>
