import { ref } from 'vue'
import type { DanmuChannelType } from './useDanmuSettings'

const draggingChannel = ref<DanmuChannelType | null>(null)
const draggingFromPaneIndex = ref<number | null>(null)

export function useDragChannel() {
  function startDrag(channel: DanmuChannelType, fromPaneIndex: number | null) {
    draggingChannel.value = channel
    draggingFromPaneIndex.value = fromPaneIndex
  }

  function endDrag() {
    draggingChannel.value = null
    draggingFromPaneIndex.value = null
  }

  return {
    draggingChannel,
    draggingFromPaneIndex,
    startDrag,
    endDrag,
  }
}
