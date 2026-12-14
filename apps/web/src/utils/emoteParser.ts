export type EmoteSegment =
  | { kind: 'text'; text: string }
  | { kind: 'image'; alt: string; url: string }

const TOKEN_REGEX = /(\[[^\[\]\s]{1,24}\]|\/\{[a-zA-Z]{1,8})/g

export function parseMessageContent(
  content: string,
  emotes?: Record<string, string>
): EmoteSegment[] {
  if (!content) return []
  if (!emotes || Object.keys(emotes).length === 0) {
    return [{ kind: 'text', text: content }]
  }

  const segments: EmoteSegment[] = []
  let lastIndex = 0

  for (const match of content.matchAll(TOKEN_REGEX)) {
    const token = match[0]
    const idx = match.index ?? 0
    const url = emotes[token]

    if (!url) continue

    if (idx > lastIndex) {
      segments.push({ kind: 'text', text: content.slice(lastIndex, idx) })
    }

    segments.push({ kind: 'image', alt: token, url })
    lastIndex = idx + token.length
  }

  if (lastIndex < content.length) {
    segments.push({ kind: 'text', text: content.slice(lastIndex) })
  }

  return segments.length > 0 ? segments : [{ kind: 'text', text: content }]
}
