<script setup lang="ts">
import { computed, ref } from 'vue'
import { Trash2, SlidersHorizontal } from 'lucide-vue-next'
import { useDanmuSocket } from './composables/useDanmuSocket'
import { useTheme } from './composables/useTheme'
import { useDanmuSettings } from './composables/useDanmuSettings'
import SidebarPanel from './components/SidebarPanel.vue'
import FilterToolbar from './components/FilterToolbar.vue'
import MultiPaneWorkspace from './components/MultiPaneWorkspace.vue'
import DanmuSettingsPanel from './components/DanmuSettingsPanel.vue'
import OnboardingModal from './components/OnboardingModal.vue'

const ONBOARDING_KEY = 'douyu_danmu_onboarding_done'

function shouldShowOnboarding(): boolean {
  try {
    return localStorage.getItem(ONBOARDING_KEY) !== '1'
  } catch {
    return false
  }
}

const {
  settings,
  resetSettings,
  moveChannelToPane,
  moveChannelToNewPane,
  removeChannelFromPanes,
  updatePaneRatios,
} = useDanmuSettings()
const maxMessagesLimit = computed(() => settings.value.maxMessages)

const {
  connectionState,
  statusText,
  errorMessage,
  currentPlatform,
  currentRoomId,
  roomInfo,
  messages,
  recentRooms,
  stats,
  connectRoom,
  disconnectRoom,
  clearMessages,
} = useDanmuSocket(maxMessagesLimit)

const searchQuery = ref('')
const sidebarOpen = ref(false)
const settingsOpen = ref(false)
const onboardingOpen = ref(shouldShowOnboarding())
const { theme, toggleTheme } = useTheme()

function closeOnboarding() {
  onboardingOpen.value = false
  try {
    localStorage.setItem(ONBOARDING_KEY, '1')
  } catch {
    // ignore storage errors
  }
}

const filteredMessages = computed(() => {
  const kw = searchQuery.value.trim().toLowerCase()
  if (!kw) return messages.value
  return messages.value.filter((msg) => {
    const nick = (msg.user?.nickname || '').toLowerCase()
    const content = (msg.content || '').toLowerCase()
    const giftName = (msg.gift?.name || '').toLowerCase()
    return nick.includes(kw) || content.includes(kw) || giftName.includes(kw)
  })
})
</script>

<template>
  <div class="app-shell">
    <div class="main-workspace">
      <FilterToolbar
        v-model:search-query="searchQuery"
        :filtered-count="filteredMessages.length"
        :theme="theme"
        :platform="currentPlatform"
        :room-id="currentRoomId"
        :room-info="roomInfo"
        :connection-state="connectionState"
        :settings="settings"
        @toggle-theme="toggleTheme"
        @open-sidebar="sidebarOpen = true"
        @remove-from-panes="removeChannelFromPanes"
        @move-to-pane="moveChannelToPane"
        @move-to-new-pane="moveChannelToNewPane"
      />

      <MultiPaneWorkspace
        :messages="filteredMessages"
        :connection-state="connectionState"
        :settings="settings"
        @update-ratios="updatePaneRatios"
        @move-to-pane="moveChannelToPane"
        @move-to-new-pane="moveChannelToNewPane"
        @remove-from-panes="removeChannelFromPanes"
        @open-room-panel="sidebarOpen = true"
      />
    </div>

    <SidebarPanel
      :open="sidebarOpen"
      :platform="currentPlatform"
      :room-id="currentRoomId"
      :connection-state="connectionState"
      :status-text="statusText"
      :error-message="errorMessage"
      :room-info="roomInfo"
      :recent-rooms="recentRooms"
      :stats="stats"
      @connect="connectRoom"
      @disconnect="disconnectRoom"
      @close="sidebarOpen = false"
    />

    <!-- Bottom-Right Floating Action Dock -->
    <div class="floating-dock" data-tour="floating-dock" role="toolbar" aria-label="快捷操作">
      <button
        type="button"
        class="dock-btn"
        aria-label="清空当前消息"
        title="清空当前消息"
        @click="clearMessages"
      >
        <Trash2 :size="17" aria-hidden="true" />
      </button>
      <button
        type="button"
        class="dock-btn dock-btn-primary"
        aria-label="打开弹幕显示与布局设置"
        title="显示与布局设置"
        @click="settingsOpen = true"
      >
        <SlidersHorizontal :size="17" aria-hidden="true" />
      </button>
    </div>

    <DanmuSettingsPanel
      :open="settingsOpen"
      :settings="settings"
      @close="settingsOpen = false"
      @reset="resetSettings"
      @open-guide="onboardingOpen = true"
    />

    <OnboardingModal
      :open="onboardingOpen"
      @close="closeOnboarding"
    />
  </div>
</template>

<style scoped>
.floating-dock {
  position: fixed;
  right: calc(24px + env(safe-area-inset-right, 0px));
  bottom: calc(20px + env(safe-area-inset-bottom, 0px));
  z-index: 40;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px;
  border-radius: 999px;
  background-color: var(--color-card);
  border: 1px solid var(--color-border-subtle);
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.28);
  backdrop-filter: blur(10px);
}

.dock-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border: none;
  border-radius: 999px;
  background-color: transparent;
  color: var(--color-muted-foreground);
  transition:
    background-color var(--transition-fast),
    color var(--transition-fast),
    transform var(--transition-fast);
}

.dock-btn:hover {
  background-color: var(--color-muted);
  color: var(--color-foreground);
  transform: translateY(-2px);
}

.dock-btn:active {
  transform: scale(0.94);
}

.dock-btn-primary {
  background-color: var(--color-primary);
  color: var(--color-on-primary);
}

.dock-btn-primary:hover {
  background-color: var(--color-primary-hover);
  color: var(--color-on-primary);
}

@media (max-width: 640px) {
  .floating-dock {
    right: calc(14px + env(safe-area-inset-right, 0px));
    bottom: calc(14px + env(safe-area-inset-bottom, 0px));
  }
}
</style>
