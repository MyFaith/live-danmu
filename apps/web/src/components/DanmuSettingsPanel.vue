<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { X, RotateCcw, SlidersHorizontal, HelpCircle } from 'lucide-vue-next'
import type { DanmuDensity, DanmuSettings } from '../composables/useDanmuSettings'

const props = defineProps<{
  open: boolean
  settings: DanmuSettings
}>()

const emit = defineEmits<{
  close: []
  reset: []
  'open-guide': []
}>()

const densityOptions: { value: DanmuDensity; label: string }[] = [
  { value: 'compact', label: '紧凑' },
  { value: 'normal', label: '适中' },
  { value: 'relaxed', label: '宽松' },
]

const maxMessageOptions = [100, 300, 500, 1000]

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
    <Transition name="drawer">
      <div v-if="open" class="settings-backdrop" @click.self="emit('close')">
        <aside
          class="settings-drawer"
          role="dialog"
          aria-modal="true"
          aria-labelledby="settings-panel-title"
        >
        <header class="drawer-header">
          <div class="drawer-title-group">
            <SlidersHorizontal :size="18" class="title-icon" aria-hidden="true" />
            <h2 id="settings-panel-title" class="drawer-title">弹幕显示设置</h2>
          </div>
          <button
            type="button"
            class="close-btn"
            aria-label="关闭设置面板"
            @click="emit('close')"
          >
            <X :size="18" aria-hidden="true" />
          </button>
        </header>

        <div class="drawer-body">
          <!-- Typography & Layout -->
          <section class="settings-section">
            <h3 class="section-title">排版与外观</h3>

            <div class="control-item">
              <div class="control-label-row">
                <label for="setting-font-size" class="control-label">弹幕字号</label>
                <span class="control-value tabular-nums">{{ settings.fontSize }} px</span>
              </div>
              <div class="range-row">
                <span class="range-bound tabular-nums">12</span>
                <input
                  id="setting-font-size"
                  v-model.number="settings.fontSize"
                  type="range"
                  min="12"
                  max="24"
                  step="1"
                  class="range-slider"
                />
                <span class="range-bound tabular-nums">24</span>
              </div>
            </div>

            <div class="control-item">
              <span class="control-label">行间距与密度</span>
              <div class="segmented-group" role="group" aria-label="行间距与密度">
                <button
                  v-for="opt in densityOptions"
                  :key="opt.value"
                  type="button"
                  class="segmented-btn"
                  :class="{ active: settings.density === opt.value }"
                  @click="settings.density = opt.value"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>

            <div class="control-item">
              <div class="control-label-row">
                <label for="setting-opacity" class="control-label">消息卡片背景浓度</label>
                <span class="control-value tabular-nums">{{ settings.cardOpacity }}%</span>
              </div>
              <div class="range-row">
                <span class="range-bound tabular-nums">20%</span>
                <input
                  id="setting-opacity"
                  v-model.number="settings.cardOpacity"
                  type="range"
                  min="20"
                  max="100"
                  step="5"
                  class="range-slider"
                />
                <span class="range-bound tabular-nums">100%</span>
              </div>
            </div>
          </section>

          <!-- Visibility Toggles -->
          <section class="settings-section">
            <h3 class="section-title">显示元素</h3>

            <div class="switch-row">
              <div class="switch-info">
                <label for="toggle-timestamp" class="control-label">显示发送时间</label>
                <span class="control-hint">在每条消息左侧展示时分秒</span>
              </div>
              <button
                id="toggle-timestamp"
                type="button"
                role="switch"
                :aria-checked="settings.showTimestamp"
                class="switch-btn"
                :class="{ checked: settings.showTimestamp }"
                @click="settings.showTimestamp = !settings.showTimestamp"
              >
                <span class="switch-thumb" />
              </button>
            </div>

            <div class="switch-row">
              <div class="switch-info">
                <label for="toggle-badge" class="control-label">显示粉丝牌</label>
                <span class="control-hint">展示观众佩戴的直播间粉丝徽章</span>
              </div>
              <button
                id="toggle-badge"
                type="button"
                role="switch"
                :aria-checked="settings.showBadge"
                class="switch-btn"
                :class="{ checked: settings.showBadge }"
                @click="settings.showBadge = !settings.showBadge"
              >
                <span class="switch-thumb" />
              </button>
            </div>

            <div class="switch-row">
              <div class="switch-info">
                <label for="toggle-level" class="control-label">显示用户等级</label>
                <span class="control-hint">在昵称前展示用户等级标签</span>
              </div>
              <button
                id="toggle-level"
                type="button"
                role="switch"
                :aria-checked="settings.showLevel"
                class="switch-btn"
                :class="{ checked: settings.showLevel }"
                @click="settings.showLevel = !settings.showLevel"
              >
                <span class="switch-thumb" />
              </button>
            </div>

            <div class="switch-row">
              <div class="switch-info">
                <label for="toggle-gift-icon" class="control-label">显示礼物图标</label>
                <span class="control-hint">在礼物消息中展示礼物小图标</span>
              </div>
              <button
                id="toggle-gift-icon"
                type="button"
                role="switch"
                :aria-checked="settings.showGiftIcon"
                class="switch-btn"
                :class="{ checked: settings.showGiftIcon }"
                @click="settings.showGiftIcon = !settings.showGiftIcon"
              >
                <span class="switch-thumb" />
              </button>
            </div>
          </section>

          <!-- Buffer Limit -->
          <section class="settings-section">
            <h3 class="section-title">消息缓存</h3>
            <div class="control-item">
              <span class="control-label">最大保留消息条数</span>
              <div class="segmented-group" role="group" aria-label="最大保留消息条数">
                <button
                  v-for="limit in maxMessageOptions"
                  :key="limit"
                  type="button"
                  class="segmented-btn tabular-nums"
                  :class="{ active: settings.maxMessages === limit }"
                  @click="settings.maxMessages = limit"
                >
                  {{ limit }}
                </button>
              </div>
            </div>
          </section>
        </div>

        <footer class="drawer-footer">
          <button
            type="button"
            class="footer-btn"
            @click="emit('close'); emit('open-guide')"
          >
            <HelpCircle :size="15" aria-hidden="true" />
            <span>使用引导</span>
          </button>
          <button type="button" class="footer-btn" @click="emit('reset')">
            <RotateCcw :size="15" aria-hidden="true" />
            <span>恢复默认</span>
          </button>
        </footer>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 100;
  background-color: rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(3px);
  display: flex;
  justify-content: flex-end;
}

.settings-drawer {
  width: 360px;
  max-width: 100vw;
  height: 100%;
  background-color: var(--color-card);
  color: var(--color-foreground);
  border-left: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  box-shadow: -8px 0 32px rgba(0, 0, 0, 0.25);
}

.drawer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.drawer-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.title-icon {
  color: var(--color-primary);
}

.drawer-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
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
}

.close-btn:hover {
  background-color: var(--color-muted);
  color: var(--color-foreground);
}

.drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.settings-section {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.section-title {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-muted-foreground);
  letter-spacing: 0.03em;
}

.control-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.control-label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.control-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-foreground);
}

.control-value {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-primary);
}

.control-hint {
  font-size: 12px;
  color: var(--color-muted-foreground);
}

.range-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.range-bound {
  font-size: 11px;
  color: var(--color-muted-foreground);
  min-width: 28px;
  text-align: center;
}

.range-slider {
  flex: 1;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.segmented-group {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: 4px;
  padding: 4px;
  border-radius: var(--radius-md);
  background-color: var(--color-background);
  border: 1px solid var(--color-border-subtle);
}

.segmented-btn {
  height: 32px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-muted-foreground);
  font-size: 12px;
  font-weight: 600;
  transition: all var(--transition-fast);
}

.segmented-btn:hover {
  color: var(--color-foreground);
}

.segmented-btn.active {
  background-color: var(--color-primary);
  color: var(--color-on-primary);
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 0;
}

.switch-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.switch-btn {
  position: relative;
  width: 44px;
  height: 24px;
  border-radius: 999px;
  border: none;
  background-color: var(--color-muted);
  padding: 2px;
  transition: background-color var(--transition-fast);
  flex-shrink: 0;
}

.switch-btn.checked {
  background-color: var(--color-primary);
}

.switch-thumb {
  display: block;
  width: 20px;
  height: 20px;
  border-radius: 999px;
  background-color: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
  transition: transform 260ms var(--ease-spring);
}

.drawer-enter-active,
.drawer-leave-active {
  transition: opacity 280ms var(--ease-smooth);
}

.drawer-enter-active .settings-drawer,
.drawer-leave-active .settings-drawer {
  transition: transform 340ms var(--ease-smooth);
}

.drawer-enter-from,
.drawer-leave-to {
  opacity: 0;
}

.drawer-enter-from .settings-drawer,
.drawer-leave-to .settings-drawer {
  transform: translateX(100%);
}

.switch-btn.checked .switch-thumb {
  transform: translateX(20px);
}

.drawer-footer {
  padding: 14px 20px calc(14px + env(safe-area-inset-bottom, 0px));
  border-top: 1px solid var(--color-border-subtle);
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.footer-btn {
  height: 40px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-background);
  color: var(--color-foreground);
  font-size: 13px;
  font-weight: 600;
  transition: background-color var(--transition-fast), border-color var(--transition-fast);
}

.footer-btn:hover {
  background-color: var(--color-card-elevated);
  border-color: var(--color-border);
}

@media (max-width: 640px) {
  .settings-drawer {
    width: 100vw;
  }
}
</style>
