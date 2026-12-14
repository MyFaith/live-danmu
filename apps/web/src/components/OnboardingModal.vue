<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowRight, ArrowLeft, Check, X, Sparkles } from 'lucide-vue-next'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  close: []
}>()

interface TourStep {
  selector: string
  title: string
  desc: string
  actionHint: string
}

const steps: TourStep[] = [
  {
    selector: '[data-tour="room-trigger"]',
    title: '1. 选择平台并连接直播间',
    desc: '点击这里可以打开房间控制面板，切换斗鱼、哔哩哔哩或虎牙平台，输入数字房间号或英文别名即可开始接收实时弹幕，并支持最近房间一键切换。',
    actionHint: '你可以直接点击高亮的房间胶囊试试，或点“下一步”继续。',
  },
  {
    selector: '[data-tour="top-pool"], [data-tour="pane-bar"]',
    title: '2. 向下拖拽自由编排',
    desc: '按住顶部的「弹幕、醒目留言、礼物、进场、通知」模块往下拖入画面即可开始显示；拖到最底部可拆分为两栏或三栏，拖回顶栏即可隐藏，空栏会自动收起。',
    actionHint: '手机/平板可直接点击顶部或分栏里的模块胶囊快速分配位置。',
  },
  {
    selector: '[data-tour="toolbar-actions"]',
    title: '3. 实时检索与深浅色',
    desc: '在顶部输入关键词即可跨所有分栏实时过滤弹幕或用户名，右侧按钮支持一键切换深色 / 浅色模式。',
    actionHint: '随时按搜索框快速定位你关心的互动内容。',
  },
  {
    selector: '[data-tour="floating-dock"]',
    title: '4. 清空与显示设置',
    desc: '右下角悬浮按钮可一键清空当前消息，或打开显示设置面板调节弹幕字号、行距、背景浓度以及徽章/时间显隐。',
    actionHint: '所有布局与外观设置都会自动保存，祝你使用愉快！',
  },
]

const step = ref(0)
const targetRect = ref({ top: 16, left: 16, width: 160, height: 40 })
const viewport = ref({ width: window.innerWidth, height: window.innerHeight })

const PAD = 6

const spotlightBox = computed(() => {
  const top = Math.max(4, targetRect.value.top - PAD)
  const left = Math.max(4, targetRect.value.left - PAD)
  const right = Math.min(viewport.value.width - 4, targetRect.value.left + targetRect.value.width + PAD)
  const bottom = Math.min(viewport.value.height - 4, targetRect.value.top + targetRect.value.height + PAD)
  return {
    top,
    left,
    width: Math.max(24, right - left),
    height: Math.max(24, bottom - top),
    right,
    bottom,
  }
})

const backdropClipPath = computed(() => {
  const { top, left, right, bottom } = spotlightBox.value
  return `polygon(evenodd, 0 0, 100% 0, 100% 100%, 0 100%, 0 0, ${left}px ${top}px, ${left}px ${bottom}px, ${right}px ${bottom}px, ${right}px ${top}px, ${left}px ${top}px)`
})

const popoverStyle = computed(() => {
  const vw = viewport.value.width
  const vh = viewport.value.height
  const cardWidth = Math.min(340, vw - 24)
  const box = spotlightBox.value

  // Horizontal alignment: center around target, clamped inside viewport
  let left = box.left + box.width / 2 - cardWidth / 2
  left = Math.max(12, Math.min(vw - cardWidth - 12, left))

  // Vertical placement: prefer below if enough room, otherwise above
  const spaceBelow = vh - box.bottom
  const estimatedHeight = 220
  let top: number
  if (spaceBelow >= estimatedHeight || spaceBelow >= box.top) {
    top = Math.min(vh - estimatedHeight - 12, box.bottom + 14)
  } else {
    top = Math.max(12, box.top - estimatedHeight - 14)
  }

  return {
    width: `${cardWidth}px`,
    left: `${Math.round(left)}px`,
    top: `${Math.round(top)}px`,
  }
})

function updateTargetPosition() {
  viewport.value = { width: window.innerWidth, height: window.innerHeight }
  if (!props.open) return
  const current = steps[step.value]
  if (!current) return
  const el = document.querySelector(current.selector)
  if (el) {
    const rect = el.getBoundingClientRect()
    targetRect.value = {
      top: rect.top,
      left: rect.left,
      width: rect.width,
      height: rect.height,
    }
  }
}

watch(
  () => props.open,
  async (isOpen) => {
    if (isOpen) {
      step.value = 0
      await nextTick()
      updateTargetPosition()
    }
  }
)

watch(step, async () => {
  await nextTick()
  updateTargetPosition()
})

function handleNext() {
  if (step.value < steps.length - 1) {
    step.value += 1
  } else {
    emit('close')
  }
}

function handlePrev() {
  if (step.value > 0) {
    step.value -= 1
  }
}

function handleKeydown(e: KeyboardEvent) {
  if (!props.open) return
  if (e.key === 'Escape') {
    emit('close')
  } else if (e.key === 'ArrowRight') {
    handleNext()
  } else if (e.key === 'ArrowLeft') {
    handlePrev()
  }
}

onMounted(() => {
  window.addEventListener('resize', updateTargetPosition)
  window.addEventListener('keydown', handleKeydown)
  if (props.open) {
    void nextTick().then(updateTargetPosition)
  }
})

onUnmounted(() => {
  window.removeEventListener('resize', updateTargetPosition)
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="tour-fade">
      <div v-if="open" class="tour-layer">
        <!-- Dimmed Backdrop with Spotlight Cutout (target remains interactive) -->
        <div
          class="tour-backdrop"
          :style="{ clipPath: backdropClipPath }"
          aria-hidden="true"
        />

        <!-- Animated Spotlight Ring -->
        <div
          class="spotlight-ring"
          :style="{
            top: `${spotlightBox.top}px`,
            left: `${spotlightBox.left}px`,
            width: `${spotlightBox.width}px`,
            height: `${spotlightBox.height}px`,
          }"
          aria-hidden="true"
        />

        <!-- Floating Coachmark Card -->
        <section
          class="tour-popover"
          :style="popoverStyle"
          role="dialog"
          aria-modal="false"
          aria-labelledby="tour-step-title"
        >
          <header class="popover-header">
            <span class="step-pill tabular-nums">
              <Sparkles :size="12" aria-hidden="true" />
              引导 {{ step + 1 }} / {{ steps.length }}
            </span>
            <button
              type="button"
              class="close-btn"
              aria-label="关闭交互引导"
              @click="emit('close')"
            >
              <X :size="16" aria-hidden="true" />
            </button>
          </header>

          <Transition name="step-slide" mode="out-in">
            <div :key="step" class="popover-body">
              <h2 id="tour-step-title" class="tour-title">{{ steps[step].title }}</h2>
              <p class="tour-desc">{{ steps[step].desc }}</p>
              <p class="tour-hint">{{ steps[step].actionHint }}</p>
            </div>
          </Transition>

          <footer class="popover-footer">
            <button type="button" class="skip-btn" @click="emit('close')">跳过</button>
            <div class="nav-btns">
              <button v-if="step > 0" type="button" class="prev-btn" @click="handlePrev">
                <ArrowLeft :size="14" aria-hidden="true" />
                <span>上一步</span>
              </button>
              <button type="button" class="next-btn" @click="handleNext">
                <span>{{ step === steps.length - 1 ? '完成' : '下一步' }}</span>
                <Check v-if="step === steps.length - 1" :size="14" aria-hidden="true" />
                <ArrowRight v-else :size="14" aria-hidden="true" />
              </button>
            </div>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.tour-layer {
  position: fixed;
  inset: 0;
  z-index: 90;
  pointer-events: none;
}

.tour-backdrop {
  position: fixed;
  inset: 0;
  background-color: rgba(5, 8, 22, 0.62);
  pointer-events: auto;
  transition: clip-path 360ms var(--ease-smooth);
}

.spotlight-ring {
  position: fixed;
  border-radius: 12px;
  border: 2px solid var(--color-ring);
  box-shadow:
    0 0 0 4px rgba(129, 140, 248, 0.22),
    0 0 24px rgba(99, 102, 241, 0.45);
  pointer-events: none;
  transition:
    top 360ms var(--ease-smooth),
    left 360ms var(--ease-smooth),
    width 360ms var(--ease-smooth),
    height 360ms var(--ease-smooth);
}

.tour-popover {
  position: fixed;
  pointer-events: auto;
  border-radius: 16px;
  background-color: var(--color-card);
  color: var(--color-foreground);
  border: 1px solid var(--color-border);
  box-shadow: 0 18px 46px rgba(0, 0, 0, 0.42);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  transition:
    top 360ms var(--ease-smooth),
    left 360ms var(--ease-smooth);
}

.popover-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.step-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border-radius: 999px;
  background-color: var(--color-card-elevated);
  color: var(--color-primary);
  font-size: 11px;
  font-weight: 700;
}

.close-btn {
  width: 30px;
  height: 30px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-muted-foreground);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background-color var(--transition-fast), color var(--transition-fast);
}

.close-btn:hover {
  background-color: var(--color-muted);
  color: var(--color-foreground);
}

.popover-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tour-title {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
}

.tour-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--color-foreground);
}

.tour-hint {
  margin: 2px 0 0;
  padding: 7px 10px;
  border-radius: var(--radius-sm);
  background-color: var(--color-background);
  border: 1px solid var(--color-border-subtle);
  font-size: 12px;
  color: var(--color-muted-foreground);
  line-height: 1.5;
}

.popover-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 4px;
}

.skip-btn {
  height: 34px;
  padding: 0 10px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-muted-foreground);
  font-size: 12px;
  transition: background-color var(--transition-fast), color var(--transition-fast);
}

.skip-btn:hover {
  background-color: var(--color-muted);
  color: var(--color-foreground);
}

.nav-btns {
  display: flex;
  align-items: center;
  gap: 6px;
}

.prev-btn,
.next-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 34px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  font-size: 12px;
  font-weight: 600;
  transition:
    background-color var(--transition-fast),
    transform var(--transition-fast);
}

.prev-btn {
  border: 1px solid var(--color-border-subtle);
  background-color: var(--color-background);
  color: var(--color-foreground);
}

.prev-btn:hover {
  background-color: var(--color-muted);
}

.next-btn {
  border: none;
  background-color: var(--color-primary);
  color: var(--color-on-primary);
}

.next-btn:hover {
  background-color: var(--color-primary-hover);
}

.prev-btn:active,
.next-btn:active {
  transform: scale(0.96);
}

.tour-fade-enter-active,
.tour-fade-leave-active {
  transition: opacity 280ms var(--ease-smooth);
}

.tour-fade-enter-from,
.tour-fade-leave-to {
  opacity: 0;
}

.step-slide-enter-active,
.step-slide-leave-active {
  transition: opacity 180ms var(--ease-smooth), transform 180ms var(--ease-smooth);
}

.step-slide-enter-from {
  opacity: 0;
  transform: translateX(10px);
}

.step-slide-leave-to {
  opacity: 0;
  transform: translateX(-10px);
}
</style>
