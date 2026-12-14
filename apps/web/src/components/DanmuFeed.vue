<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import type { ConnectionState, DanmuMessage } from '@live-danmu/shared'
import type { DanmuSettings } from '../composables/useDanmuSettings'
import { parseMessageContent } from '../utils/emoteParser'
import {
  Gift,
  Sparkles,
  LogIn,
  TrendingUp,
  Award,
  ShieldAlert,
  ArrowDown,
  MessageSquareDashed,
} from 'lucide-vue-next'

const props = defineProps<{
  messages: DanmuMessage[]
  connectionState: ConnectionState
  settings: DanmuSettings
  hasModules: boolean
}>()

const emit = defineEmits<{
  'open-room-panel': []
}>()

const feedRef = ref<HTMLElement | null>(null)
const showJumpBottom = ref(false)

function formatTime(ts: number): string {
  const d = new Date(ts)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

function scrollToBottom(smooth = false) {
  const el = feedRef.value
  if (!el) return
  el.scrollTo({
    top: el.scrollHeight,
    behavior: smooth ? 'smooth' : 'auto',
  })
  showJumpBottom.value = false
}

function handleScroll() {
  const el = feedRef.value
  if (!el) return
  const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight
  showJumpBottom.value = distanceFromBottom > 80
}

function handleJumpClick() {
  scrollToBottom(true)
}

watch(
  () => props.messages.length,
  async () => {
    if (showJumpBottom.value) {
      return
    }
    await nextTick()
    scrollToBottom(false)
  }
)
</script>

<template>
  <div
    class="feed-wrapper"
    :class="[
      `density-${settings.density}`,
      {
        'hide-timestamp': !settings.showTimestamp,
        'hide-badge': !settings.showBadge,
        'hide-level': !settings.showLevel,
        'hide-gift-icon': !settings.showGiftIcon,
      },
    ]"
    :style="{
      '--danmu-font-size': `${settings.fontSize}px`,
      '--danmu-card-opacity': `${settings.cardOpacity / 100}`,
    }"
  >
    <main
      ref="feedRef"
      class="danmu-feed"
      aria-label="实时弹幕消息流"
      aria-live="polite"
      @scroll="handleScroll"
    >
      <!-- Empty State -->
      <div v-if="messages.length === 0" class="empty-state">
        <div class="empty-icon" aria-hidden="true">
          <MessageSquareDashed :size="36" />
        </div>
        <h2 class="empty-title">
          {{
            !hasModules
              ? '当前画面尚未添加显示模块'
              : connectionState === 'connected'
                ? '正在等待直播间消息...'
                : '尚未开始接收弹幕'
          }}
        </h2>
        <p class="empty-desc">
          {{
            !hasModules
              ? '请将顶部的「弹幕、醒目留言、礼物、进场、通知」模块拖入此栏（手机/平板可直接点击顶部模块），即可实时查看对应内容。'
              : connectionState === 'connected'
                ? '已成功接入弹幕通道，当直播间有新弹幕、礼物或观众进场时会实时显示在这里。'
                : '点击左上角房间标签或下方按钮选择平台并输入房间号，即可实时查看弹幕与礼物动态。'
          }}
        </p>
        <button
          v-if="hasModules && connectionState !== 'connected' && connectionState !== 'connecting'"
          type="button"
          class="empty-connect-btn"
          @click="emit('open-room-panel')"
        >
          选择并连接直播间
        </button>
      </div>

      <!-- Message List -->
      <div
        v-for="item in messages"
        :key="item.id"
        v-memo="[item.id]"
        class="msg-row"
        :class="`type-${item.type}`"
      >
        <span class="msg-time tabular-nums">{{ formatTime(item.timestamp) }}</span>

        <!-- Type Icon for non-chat events -->
        <span v-if="item.type === 'gift'" class="event-icon icon-gift" aria-hidden="true">
          <Gift :size="15" />
        </span>
        <span v-else-if="item.type === 'superchat'" class="event-icon icon-super" aria-hidden="true">
          <Sparkles :size="15" />
        </span>
        <span v-else-if="item.type === 'enter'" class="event-icon icon-enter" aria-hidden="true">
          <LogIn :size="14" />
        </span>
        <span v-else-if="item.type === 'rankup'" class="event-icon icon-rank" aria-hidden="true">
          <TrendingUp :size="14" />
        </span>
        <span v-else-if="item.type === 'badgeup'" class="event-icon icon-badge" aria-hidden="true">
          <Award :size="14" />
        </span>
        <span v-else-if="item.type === 'ban'" class="event-icon icon-ban" aria-hidden="true">
          <ShieldAlert :size="14" />
        </span>

        <div class="msg-body">
          <!-- Badge -->
          <span
            v-if="item.user?.badgeName && item.user?.badgeLevel"
            class="fan-badge"
          >
            <span class="badge-name">{{ item.user.badgeName }}</span>
            <span class="badge-lv tabular-nums">{{ item.user.badgeLevel }}</span>
          </span>

          <!-- Level -->
          <span v-if="item.user?.level" class="user-level tabular-nums">
            Lv.{{ item.user.level }}
          </span>

          <!-- Nickname -->
          <span v-if="item.user?.nickname" class="user-name">
            {{ item.user.nickname }}
          </span>

          <!-- Content by type -->
          <template v-if="item.type === 'chat' || item.type === 'superchat'">
            <span class="msg-sep" aria-hidden="true">：</span>
            <img
              v-if="item.bigEmoteUrl"
              :src="item.bigEmoteUrl"
              :alt="item.content || '表情'"
              :title="item.content"
              referrerpolicy="no-referrer"
              class="big-emote-img"
            />
            <span v-else class="msg-text">
              <template
                v-for="(seg, sIdx) in parseMessageContent(item.content || '', item.emotes)"
                :key="sIdx"
              >
                <img
                  v-if="seg.kind === 'image'"
                  :src="seg.url"
                  :alt="seg.alt"
                  :title="seg.alt"
                  referrerpolicy="no-referrer"
                  class="inline-emote-img"
                />
                <template v-else>{{ seg.text }}</template>
              </template>
            </span>
          </template>

          <template v-else-if="item.type === 'gift' && item.gift">
            <span class="gift-action">赠送了</span>
            <img
              v-if="item.gift.icon"
              :src="item.gift.icon"
              :alt="item.gift.name"
              referrerpolicy="no-referrer"
              class="gift-thumb"
              @error="($event.target as HTMLImageElement).style.display = 'none'"
            />
            <span class="gift-name">{{ item.gift.name }}</span>
            <span class="gift-count tabular-nums">× {{ item.gift.count }}</span>
            <span v-if="item.gift.hits > 1" class="gift-hits tabular-nums">
              {{ item.gift.hits }} 连击
            </span>
          </template>

          <template v-else-if="item.type === 'enter'">
            <span class="muted-action">进入直播间</span>
          </template>

          <template v-else-if="item.type === 'rankup'">
            <span class="notice-action">
              用户等级提升至 Lv.{{ item.meta?.newLevel ?? item.user?.level }}
            </span>
          </template>

          <template v-else-if="item.type === 'badgeup'">
            <span class="notice-action">
              粉丝牌升级：{{ item.meta?.prevLevel }} 级 → {{ item.meta?.newLevel }} 级
            </span>
          </template>

          <template v-else-if="item.type === 'ban'">
            <span class="ban-action">已被房间管理员禁言</span>
          </template>
        </div>
      </div>
    </main>

    <Transition name="float-up">
      <button
        v-if="showJumpBottom"
        type="button"
        class="jump-bottom-btn"
        aria-label="回到底部最新弹幕"
        @click="handleJumpClick"
      >
        <ArrowDown :size="15" aria-hidden="true" />
        <span>回到底部</span>
      </button>
    </Transition>
  </div>
</template>

<style scoped>
.feed-wrapper {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.danmu-feed {
  flex: 1;
  overflow-y: auto;
  padding: 14px 20px 28px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  transition: gap var(--transition-medium);
}

.density-compact .danmu-feed {
  gap: 3px;
}

.density-relaxed .danmu-feed {
  gap: 10px;
}

.empty-state {
  margin: auto;
  max-width: 380px;
  text-align: center;
  padding: 36px 20px;
}

.empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  border-radius: 999px;
  background-color: var(--color-card);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-muted-foreground);
  margin-bottom: 14px;
}

.empty-title {
  margin: 0 0 8px;
  font-size: 16px;
  font-weight: 600;
  color: var(--color-foreground);
}

.empty-desc {
  margin: 0;
  font-size: 13px;
  color: var(--color-muted-foreground);
  line-height: 1.6;
}

.empty-connect-btn {
  margin-top: 16px;
  height: 38px;
  padding: 0 18px;
  border: none;
  border-radius: 999px;
  background-color: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 13px;
  font-weight: 600;
  transition: background-color var(--transition-fast), transform var(--transition-fast);
}

.empty-connect-btn:hover {
  background-color: var(--color-primary-hover);
  transform: translateY(-1px);
}

.empty-connect-btn:active {
  transform: scale(0.97);
}

.msg-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 7px 12px;
  border-radius: var(--radius-md);
  background-color: var(--color-msg-bg);
  opacity: var(--danmu-card-opacity, 1);
  border: 1px solid transparent;
  line-height: 1.55;
  word-break: break-word;
  animation: msg-enter 240ms var(--ease-smooth) backwards;
  transition:
    background-color var(--transition-fast),
    padding var(--transition-medium),
    opacity var(--transition-medium),
    font-size var(--transition-fast);
}

@keyframes msg-enter {
  from {
    opacity: 0;
    transform: translateY(8px) scale(0.99);
  }
  to {
    opacity: var(--danmu-card-opacity, 1);
    transform: translateY(0) scale(1);
  }
}

.density-compact .msg-row {
  padding: 4px 10px;
  line-height: 1.4;
}

.density-relaxed .msg-row {
  padding: 10px 14px;
  line-height: 1.7;
}

.hide-timestamp .msg-time,
.hide-badge .fan-badge,
.hide-level .user-level,
.hide-gift-icon .gift-thumb {
  display: none;
}

.msg-row:hover {
  background-color: var(--color-card);
}

.msg-row.type-gift {
  background: var(--color-msg-gift-bg);
  border-color: rgba(245, 158, 11, 0.3);
}

.msg-row.type-superchat {
  background: var(--color-msg-super-bg);
  border-color: rgba(129, 140, 248, 0.4);
}

.msg-row.type-enter {
  background-color: transparent;
  padding-top: 4px;
  padding-bottom: 4px;
  color: var(--color-muted-foreground);
}

.msg-row.type-ban {
  background-color: rgba(239, 68, 68, 0.1);
  border-color: rgba(239, 68, 68, 0.28);
}

.msg-time {
  font-size: 11px;
  color: var(--color-time);
  flex-shrink: 0;
  user-select: none;
}

.event-icon {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  transform: translateY(2px);
}

.icon-gift {
  color: #fbbf24;
}

.icon-super {
  color: #a5b4fc;
}

.icon-enter {
  color: #4ade80;
}

.icon-rank {
  color: #38bdf8;
}

.icon-badge {
  color: #fb923c;
}

.icon-ban {
  color: #f87171;
}

.msg-body {
  flex: 1;
  min-width: 0;
  font-size: var(--danmu-font-size, 14px);
}

.fan-badge {
  display: inline-flex;
  align-items: center;
  border-radius: 4px;
  overflow: hidden;
  font-size: 11px;
  font-weight: 600;
  margin-right: 6px;
  vertical-align: baseline;
  border: 1px solid var(--color-badge-border);
}

.badge-name {
  padding: 0 5px;
  background-color: var(--color-badge-bg);
  color: var(--color-badge-text);
}

.badge-lv {
  padding: 0 4px;
  background-color: var(--color-badge-lv-bg);
  color: var(--color-badge-lv-text);
}

.user-level {
  display: inline-block;
  margin-right: 6px;
  padding: 0 5px;
  border-radius: 4px;
  background-color: var(--color-level-bg);
  color: var(--color-level-text);
  font-size: 11px;
  font-weight: 600;
}

.user-name {
  font-weight: 600;
  color: var(--color-user-name);
}

.type-enter .user-name {
  color: var(--color-enter-name);
  font-weight: 500;
}

.msg-sep {
  color: var(--color-muted-foreground);
}

.msg-text {
  color: var(--color-foreground);
}

.inline-emote-img {
  display: inline-block;
  height: calc(var(--danmu-font-size, 14px) * 1.45);
  width: auto;
  vertical-align: text-bottom;
  margin: 0 2px;
}

.big-emote-img {
  display: inline-block;
  height: calc(var(--danmu-font-size, 14px) * 2.6);
  width: auto;
  vertical-align: middle;
  border-radius: 6px;
}

.gift-action {
  margin: 0 6px;
  color: var(--color-muted-foreground);
}

.gift-thumb {
  width: 18px;
  height: 18px;
  object-fit: contain;
  vertical-align: text-bottom;
  margin-right: 4px;
}

.gift-name {
  font-weight: 600;
  color: var(--color-gift-name);
}

.gift-count {
  margin-left: 5px;
  font-weight: 700;
  color: var(--color-gift-count);
}

.gift-hits {
  margin-left: 8px;
  padding: 1px 6px;
  border-radius: 999px;
  background-color: var(--color-gift-hits-bg);
  color: var(--color-gift-hits-text);
  font-size: 11px;
  font-weight: 600;
}

.muted-action {
  margin-left: 6px;
  color: var(--color-muted-foreground);
  font-size: calc(var(--danmu-font-size, 14px) * 0.92);
}

.notice-action {
  margin-left: 6px;
  color: var(--color-notice-text);
  font-size: calc(var(--danmu-font-size, 14px) * 0.92);
}

.ban-action {
  margin-left: 6px;
  color: var(--color-ban-text);
  font-size: calc(var(--danmu-font-size, 14px) * 0.92);
}

.jump-bottom-btn {
  position: absolute;
  right: 24px;
  bottom: 74px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 14px;
  border-radius: 999px;
  border: 1px solid var(--color-border);
  background-color: var(--color-primary);
  color: var(--color-on-primary);
  font-size: 12px;
  font-weight: 600;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.45);
  transition: transform var(--transition-fast), background-color var(--transition-fast);
}

.jump-bottom-btn:hover {
  background-color: var(--color-primary-hover);
  transform: translateY(-2px);
}

.jump-bottom-btn:active {
  transform: translateY(0) scale(0.97);
}

.float-up-enter-active,
.float-up-leave-active {
  transition:
    opacity 240ms var(--ease-smooth),
    transform 240ms var(--ease-smooth);
}

.float-up-enter-from,
.float-up-leave-to {
  opacity: 0;
  transform: translateY(12px) scale(0.92);
}

@media (max-width: 640px) {
  .danmu-feed {
    padding: 10px 12px 76px;
  }

  .jump-bottom-btn {
    right: 14px;
    bottom: calc(74px + env(safe-area-inset-bottom, 0px));
  }
}
</style>
