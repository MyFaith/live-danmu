<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import type { ConnectionState, LivePlatform, RoomInfo } from '@live-danmu/shared'
import type { RecentRoom } from '../composables/useDanmuSocket'
import {
  Radio,
  Play,
  Square,
  Flame,
  MessageSquare,
  Gift,
  Users,
  Activity,
  History,
  AlertCircle,
  X,
} from 'lucide-vue-next'

const props = defineProps<{
  open: boolean
  platform: LivePlatform
  roomId: string
  connectionState: ConnectionState
  statusText: string
  errorMessage: string
  roomInfo: RoomInfo | null
  recentRooms: RecentRoom[]
  stats: {
    total: number
    chat: number
    gift: number
    enter: number
  }
}>()

const emit = defineEmits<{
  connect: [roomId: string, platform: LivePlatform]
  disconnect: []
  close: []
}>()

const selectedPlatform = ref<LivePlatform>(props.platform)
const inputRoomId = ref(props.roomId)
const avatarLoadError = ref(false)

watch(
  () => props.roomInfo?.avatar,
  () => {
    avatarLoadError.value = false
  }
)

watch(
  () => props.platform,
  (val) => {
    selectedPlatform.value = val
  }
)

watch(
  () => props.roomId,
  (val) => {
    inputRoomId.value = val
  }
)

const isActive = () =>
  props.connectionState === 'connected' ||
  props.connectionState === 'connecting' ||
  props.connectionState === 'reconnecting'

function handleSubmit() {
  const clean = inputRoomId.value.trim()
  emit('connect', clean, selectedPlatform.value)
  if (/^[a-zA-Z0-9_-]{1,32}$/.test(clean)) {
    emit('close')
  }
}

function selectRecent(item: RecentRoom) {
  selectedPlatform.value = item.platform
  inputRoomId.value = item.roomId
  emit('connect', item.roomId, item.platform)
  emit('close')
}

function formatHot(hot?: number): string {
  if (!hot) return '-'
  if (hot >= 10000) return `${(hot / 10000).toFixed(1)} 万`
  return String(hot)
}

function handleKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.open) {
    emit('close')
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="left-drawer">
      <div v-if="open" class="sidebar-backdrop" @click.self="emit('close')">
        <aside
          class="sidebar-drawer"
          role="dialog"
          aria-modal="true"
          aria-label="直播间控制面板"
        >
          <!-- Brand -->
          <div class="brand-header">
            <div class="brand-icon" aria-hidden="true">
              <Radio :size="20" />
            </div>
            <div class="brand-text">
              <h1 class="brand-title">直播弹幕助手</h1>
              <p class="brand-subtitle">多平台实时互动监控台</p>
            </div>
            <button
              type="button"
              class="close-btn"
              aria-label="关闭控制面板"
              title="关闭控制面板"
              @click="emit('close')"
            >
              <X :size="18" aria-hidden="true" />
            </button>
          </div>

          <div class="drawer-scroll">
            <!-- Room Connect Form -->
            <section class="panel-card" aria-labelledby="room-control-heading">
              <h2 id="room-control-heading" class="section-label">房间连接</h2>
              <form class="room-form" @submit.prevent="handleSubmit">
                <div class="platform-tabs" role="tablist" aria-label="选择直播平台">
                  <button
                    type="button"
                    role="tab"
                    :aria-selected="selectedPlatform === 'douyu'"
                    class="platform-tab"
                    :class="{ active: selectedPlatform === 'douyu' }"
                    @click="selectedPlatform = 'douyu'"
                  >
                    斗鱼
                  </button>
                  <button
                    type="button"
                    role="tab"
                    :aria-selected="selectedPlatform === 'bilibili'"
                    class="platform-tab"
                    :class="{ active: selectedPlatform === 'bilibili' }"
                    @click="selectedPlatform = 'bilibili'"
                  >
                    哔哩哔哩
                  </button>
                  <button
                    type="button"
                    role="tab"
                    :aria-selected="selectedPlatform === 'huya'"
                    class="platform-tab"
                    :class="{ active: selectedPlatform === 'huya' }"
                    @click="selectedPlatform = 'huya'"
                  >
                    虎牙
                  </button>
                </div>

                <label for="room-id-input" class="input-label">房间号 / 英文别名</label>
                <div class="input-row">
                  <input
                    id="room-id-input"
                    v-model="inputRoomId"
                    type="text"
                    maxlength="32"
                    placeholder="输入数字房间号或英文别名"
                    class="room-input"
                    :aria-invalid="Boolean(errorMessage)"
                  />
                  <button
                    v-if="!isActive()"
                    type="submit"
                    class="btn-primary"
                    aria-label="连接直播间"
                  >
                    <Play :size="16" aria-hidden="true" />
                    <span>连接</span>
                  </button>
                  <button
                    v-else
                    type="button"
                    class="btn-danger"
                    aria-label="断开直播间连接"
                    @click="emit('disconnect')"
                  >
                    <Square :size="15" aria-hidden="true" />
                    <span>断开</span>
                  </button>
                </div>

                <Transition name="fade-slide">
                  <p v-if="errorMessage" class="error-inline" role="alert">
                    <AlertCircle :size="14" aria-hidden="true" />
                    <span>{{ errorMessage }}</span>
                  </p>
                </Transition>

                <div class="status-line">
                  <span class="status-dot" :class="`state-${connectionState}`" aria-hidden="true" />
                  <span class="status-copy">{{ statusText }}</span>
                </div>
              </form>

              <!-- Recent Rooms -->
              <div v-if="recentRooms.length > 0" class="recent-section">
                <div class="recent-title">
                  <History :size="13" aria-hidden="true" />
                  <span>最近房间</span>
                </div>
                <div class="recent-chips">
                  <button
                    v-for="item in recentRooms"
                    :key="`${item.platform}-${item.roomId}`"
                    type="button"
                    class="recent-chip"
                    :class="{ active: item.platform === platform && item.roomId === roomId && isActive() }"
                    @click="selectRecent(item)"
                  >
                    <span class="chip-platform" :class="`pf-${item.platform}`">
                      {{
                        item.platform === 'bilibili'
                          ? 'B站'
                          : item.platform === 'huya'
                            ? '虎牙'
                            : '斗鱼'
                      }}
                    </span>
                    <span class="tabular-nums">{{ item.roomId }}</span>
                    <span v-if="item.ownerName" class="chip-owner">· {{ item.ownerName }}</span>
                  </button>
                </div>
              </div>
            </section>

            <!-- Room Info Card -->
            <section class="panel-card" aria-labelledby="room-info-heading">
              <div class="card-header-row">
                <h2 id="room-info-heading" class="section-label">直播间信息</h2>
                <span v-if="roomInfo" class="live-badge" :class="{ live: roomInfo.isLive }">
                  {{ roomInfo.isLive ? '直播中' : '未开播' }}
                </span>
              </div>

              <Transition name="fade-slide" mode="out-in">
                <div v-if="roomInfo" :key="roomInfo.roomId" class="room-profile">
                  <div class="avatar-wrap">
                    <img
                      v-if="roomInfo.avatar && !avatarLoadError"
                      :src="roomInfo.avatar"
                      :alt="`${roomInfo.ownerName} 头像`"
                      referrerpolicy="no-referrer"
                      class="avatar-img"
                      @error="avatarLoadError = true"
                    />
                    <span v-else class="avatar-fallback" aria-hidden="true">
                      {{ roomInfo.ownerName.slice(0, 1) }}
                    </span>
                  </div>
                  <div class="room-meta">
                    <div class="room-title" :title="roomInfo.roomName">{{ roomInfo.roomName }}</div>
                    <div class="room-owner">主播：{{ roomInfo.ownerName }}</div>
                    <div class="room-tags">
                      <span v-if="roomInfo.cateName" class="meta-tag">{{ roomInfo.cateName }}</span>
                      <span v-if="roomInfo.hot" class="meta-tag tabular-nums">
                        <Flame :size="12" aria-hidden="true" />
                        {{ formatHot(roomInfo.hot) }}
                      </span>
                    </div>
                  </div>
                </div>

                <div v-else class="room-empty">
                  输入房间号并点击连接后，将在此显示主播与直播间状态。
                </div>
              </Transition>
            </section>

            <!-- Live KPI Stats -->
            <section class="panel-card" aria-labelledby="stats-heading">
              <h2 id="stats-heading" class="section-label">本场统计</h2>
              <div class="stats-grid">
                <div class="stat-box">
                  <div class="stat-head">
                    <Activity :size="14" class="stat-icon" aria-hidden="true" />
                    <span>总消息</span>
                  </div>
                  <div class="stat-value tabular-nums">{{ stats.total }}</div>
                </div>
                <div class="stat-box">
                  <div class="stat-head">
                    <MessageSquare :size="14" class="stat-icon icon-chat" aria-hidden="true" />
                    <span>弹幕</span>
                  </div>
                  <div class="stat-value tabular-nums">{{ stats.chat }}</div>
                </div>
                <div class="stat-box">
                  <div class="stat-head">
                    <Gift :size="14" class="stat-icon icon-gift" aria-hidden="true" />
                    <span>礼物</span>
                  </div>
                  <div class="stat-value tabular-nums">{{ stats.gift }}</div>
                </div>
                <div class="stat-box">
                  <div class="stat-head">
                    <Users :size="14" class="stat-icon icon-enter" aria-hidden="true" />
                    <span>进场</span>
                  </div>
                  <div class="stat-value tabular-nums">{{ stats.enter }}</div>
                </div>
              </div>
            </section>
          </div>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.sidebar-backdrop {
  position: fixed;
  inset: 0;
  z-index: 100;
  background-color: rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(3px);
  display: flex;
  justify-content: flex-start;
}

.sidebar-drawer {
  width: 340px;
  max-width: 100vw;
  height: 100%;
  background-color: var(--color-card);
  color: var(--color-foreground);
  border-right: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  box-shadow: 8px 0 32px rgba(0, 0, 0, 0.25);
}

.brand-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px 18px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.brand-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: var(--radius-md);
  background: linear-gradient(135deg, var(--color-primary), #6366f1);
  color: var(--color-on-primary);
  box-shadow: 0 4px 14px rgba(67, 56, 202, 0.35);
  flex-shrink: 0;
}

.brand-text {
  flex: 1;
  min-width: 0;
}

.brand-title {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.brand-subtitle {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-md);
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-muted-foreground);
  transition: background-color var(--transition-fast), color var(--transition-fast);
  flex-shrink: 0;
}

.close-btn:hover {
  background-color: var(--color-muted);
  color: var(--color-foreground);
}

.drawer-scroll {
  flex: 1;
  overflow-y: auto;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.panel-card {
  background-color: var(--color-background);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  padding: 14px;
}

.section-label {
  margin: 0 0 10px;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-muted-foreground);
  letter-spacing: 0.02em;
}

.card-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.card-header-row .section-label {
  margin: 0;
}

.input-label {
  display: block;
  font-size: 12px;
  color: var(--color-muted-foreground);
  margin-bottom: 6px;
}

.platform-tabs {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 4px;
  padding: 4px;
  margin-bottom: 12px;
  border-radius: var(--radius-md);
  background-color: var(--color-card);
  border: 1px solid var(--color-border-subtle);
}

.platform-tab {
  height: 32px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-muted-foreground);
  font-size: 12px;
  font-weight: 600;
  transition: all var(--transition-fast);
}

.platform-tab:hover {
  color: var(--color-foreground);
}

.platform-tab.active {
  background-color: var(--color-primary);
  color: var(--color-on-primary);
}

.chip-platform {
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 700;
}

.chip-platform.pf-douyu {
  background-color: rgba(249, 115, 22, 0.18);
  color: #fb923c;
}

.chip-platform.pf-bilibili {
  background-color: rgba(236, 72, 153, 0.18);
  color: #f472b6;
}

.chip-platform.pf-huya {
  background-color: rgba(14, 165, 233, 0.18);
  color: #38bdf8;
}

.input-row {
  display: flex;
  gap: 8px;
}

.room-input {
  flex: 1;
  min-width: 0;
  height: 40px;
  padding: 0 12px;
  background-color: var(--color-card);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  color: var(--color-foreground);
  transition: border-color var(--transition-fast);
}

.room-input:focus {
  border-color: var(--color-ring);
  outline: none;
}

.btn-primary,
.btn-danger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 40px;
  padding: 0 14px;
  border: none;
  border-radius: var(--radius-md);
  font-weight: 600;
  transition: background-color var(--transition-fast), transform var(--transition-fast);
  flex-shrink: 0;
}

.btn-primary {
  background-color: var(--color-primary);
  color: var(--color-on-primary);
}

.btn-primary:hover {
  background-color: var(--color-primary-hover);
}

.btn-danger {
  background-color: var(--color-danger-bg);
  color: var(--color-danger-text);
  border: 1px solid rgba(239, 68, 68, 0.35);
}

.btn-danger:hover {
  background-color: var(--color-danger-bg-hover);
}

.error-inline {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 8px 0 0;
  font-size: 12px;
  color: var(--color-danger-text);
}

.status-line {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background-color: #64748b;
  flex-shrink: 0;
}

.status-dot.state-connected {
  background-color: var(--color-accent);
  box-shadow: 0 0 8px rgba(34, 197, 94, 0.6);
}

.status-dot.state-connecting,
.status-dot.state-reconnecting {
  background-color: var(--color-warning);
}

.status-dot.state-error {
  background-color: var(--color-destructive);
}

.recent-section {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--color-border-subtle);
}

.recent-title {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--color-muted-foreground);
  margin-bottom: 8px;
}

.recent-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.recent-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  padding: 5px 10px;
  background-color: var(--color-muted);
  border: 1px solid transparent;
  border-radius: 999px;
  font-size: 12px;
  color: var(--color-foreground);
  transition: background-color var(--transition-fast), border-color var(--transition-fast);
}

.recent-chip:hover {
  background-color: var(--color-card-elevated);
  border-color: var(--color-border);
}

.recent-chip.active {
  background-color: rgba(67, 56, 202, 0.28);
  border-color: var(--color-ring);
}

.chip-owner {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 90px;
  color: var(--color-muted-foreground);
}

.live-badge {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background-color: var(--color-muted);
  color: var(--color-muted-foreground);
}

.live-badge.live {
  background-color: var(--color-live-bg);
  color: var(--color-live-text);
}

.room-profile {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}

.avatar-wrap {
  width: 44px;
  height: 44px;
  border-radius: 999px;
  overflow: hidden;
  background-color: var(--color-muted);
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.avatar-fallback {
  font-weight: 700;
  font-size: 16px;
  color: var(--color-foreground);
}

.room-meta {
  min-width: 0;
  flex: 1;
}

.room-title {
  font-weight: 600;
  font-size: 13px;
  line-height: 1.4;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.room-owner {
  margin-top: 3px;
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.room-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.meta-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: var(--radius-sm);
  background-color: var(--color-muted);
  font-size: 11px;
  color: var(--color-muted-foreground);
}

.room-empty {
  font-size: 12px;
  color: var(--color-muted-foreground);
  line-height: 1.6;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.stat-box {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background-color: var(--color-card);
  border: 1px solid var(--color-border-subtle);
}

.stat-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.stat-icon {
  color: #818cf8;
}

.icon-chat {
  color: #38bdf8;
}

.icon-gift {
  color: #fbbf24;
}

.icon-enter {
  color: #4ade80;
}

.stat-value {
  margin-top: 4px;
  font-size: 18px;
  font-weight: 700;
  color: var(--color-foreground);
}

.fade-slide-enter-active,
.fade-slide-leave-active {
  transition:
    opacity 220ms var(--ease-smooth),
    transform 220ms var(--ease-smooth);
}

.fade-slide-enter-from,
.fade-slide-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

.left-drawer-enter-active,
.left-drawer-leave-active {
  transition: opacity 280ms var(--ease-smooth);
}

.left-drawer-enter-active .sidebar-drawer,
.left-drawer-leave-active .sidebar-drawer {
  transition: transform 340ms var(--ease-smooth);
}

.left-drawer-enter-from,
.left-drawer-leave-to {
  opacity: 0;
}

.left-drawer-enter-from .sidebar-drawer,
.left-drawer-leave-to .sidebar-drawer {
  transform: translateX(-100%);
}

@media (max-width: 640px) {
  .sidebar-drawer {
    width: 100vw;
  }

  .drawer-scroll {
    padding-bottom: calc(16px + env(safe-area-inset-bottom, 0px));
  }
}
</style>
