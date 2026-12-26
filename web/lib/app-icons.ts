// Curated emoji set offered as quick picks in the icon picker. Any valid single
// emoji can also be entered directly, so normalizeAppIcon accepts arbitrary
// single-emoji grapheme clusters rather than restricting to this list.
export interface AppIconCategory {
  labelKey: string
  emojis: readonly string[]
}

export const APP_ICON_CATEGORIES: readonly AppIconCategory[] = [
  {
    labelKey: "apps.icon.category.service",
    emojis: [
      "🌐", "🖥️", "💻", "📱", "☁️", "📡", "🛰️", "🔌",
      "🚦", "🕸️", "🔗", "🛡️", "🔒", "🔓", "🚪", "📶",
      "🧭", "🔀", "🔁", "🌉", "🏗️", "🗼", "⚓", "🔔",
    ],
  },
  {
    labelKey: "apps.icon.category.data",
    emojis: [
      "🗄️", "💾", "💿", "📀", "📊", "📈", "📉", "🗃️",
      "🗂️", "📁", "📂", "📋", "📄", "📑", "🧮", "📦",
      "🔢", "🧊", "📇", "🗺️", "🧱", "🛢️", "📥", "📤",
    ],
  },
  {
    labelKey: "apps.icon.category.tool",
    emojis: [
      "🔧", "🛠️", "🔨", "⚙️", "🧰", "🪛", "🔩", "⛓️",
      "🧲", "🧪", "🔬", "🔍", "🔎", "⏱️", "⏰", "⏳",
      "🧹", "🩺", "🔑", "🔐", "🗝️", "🪝", "🧯", "🚨",
    ],
  },
  {
    labelKey: "apps.icon.category.ai",
    emojis: [
      "🤖", "🧠", "✨", "🔮", "🧬", "🦾", "🦿", "👾",
      "🛸", "👁️", "💡", "🪄", "⚛️", "🪐", "🌌", "🌠",
    ],
  },
  {
    labelKey: "apps.icon.category.business",
    emojis: [
      "🛒", "🛍️", "💳", "💰", "💸", "🪙", "🧾", "🏷️",
      "🏦", "🏢", "🏬", "🏭", "🚚", "📬", "📨", "✉️",
      "📅", "🎫", "🎁", "📞", "👥", "💼", "🤝", "📢",
    ],
  },
  {
    labelKey: "apps.icon.category.media",
    emojis: [
      "📝", "📚", "📖", "📰", "🗞️", "🔖", "📌", "📎",
      "✏️", "🖊️", "🎨", "🖼️", "🎬", "🎥", "📷", "📸",
      "🎵", "🎶", "🎙️", "🎧", "📺", "🎮", "🕹️", "🧩",
    ],
  },
  {
    labelKey: "apps.icon.category.nature",
    emojis: [
      "🐳", "🐙", "🐧", "🦊", "🐝", "🦋", "🐢", "🦕",
      "🦖", "🐉", "🦄", "🐱", "🐶", "🐻", "🐼", "🐨",
      "🦁", "🐯", "🦉", "🦅", "🦆", "🦩", "🦚", "🦈",
      "🐬", "🦞", "🌈", "☀️", "🌙", "🍀", "🌵", "🌸",
    ],
  },
  {
    labelKey: "apps.icon.category.mark",
    emojis: [
      "🚀", "🔥", "⚡", "🌟", "⭐", "💫", "🎯", "🏆",
      "🥇", "🏅", "🎖️", "👑", "💎", "❤️", "🧡", "💛",
      "💚", "💙", "💜", "🤍", "🖤", "✅", "☑️", "❗",
      "❓", "☕", "🍵", "🧋", "🍕", "🍔", "🍜", "🎂",
    ],
  },
]

const ICON_MAX_CODE_POINTS = 16
const GRAPHEME_SEGMENTER =
  typeof Intl !== "undefined" && "Segmenter" in Intl
    ? new Intl.Segmenter("en", { granularity: "grapheme" })
    : null

// Mirrors Application.isSingleEmoji on the backend: regional indicator flag
// pairs, keycap sequences, or a single Extended_Pictographic grapheme cluster
// (including ZWJ sequences, skin tones, variation selectors, and subdivision tags).
const SINGLE_EMOJI_PATTERN =
  /^(?:\p{Regional_Indicator}{2}|[0-9#*]\uFE0F?\u20E3|(?=.*\p{Emoji})(?=.*\p{Extended_Pictographic})[\p{Extended_Pictographic}\p{Emoji_Modifier}\u200D\uFE0E\uFE0F\u{E0020}-\u{E007F}]+)$/u

export function isValidAppIcon(icon: string): boolean {
  const trimmed = icon.trim()
  if (!trimmed) {
    return false
  }
  if (Array.from(trimmed).length > ICON_MAX_CODE_POINTS) {
    return false
  }
  if (GRAPHEME_SEGMENTER && Array.from(GRAPHEME_SEGMENTER.segment(trimmed)).length !== 1) {
    return false
  }
  return SINGLE_EMOJI_PATTERN.test(trimmed)
}

export function normalizeAppIcon(icon?: string | null): string | undefined {
  if (!icon) {
    return undefined
  }
  const trimmed = icon.trim()
  return isValidAppIcon(trimmed) ? trimmed : undefined
}

// user-service → US, auth-center-v2 → AC, nginx → NG
export function appInitials(name: string): string {
  const [first, second] = name.split(/[-_\s./]+/).filter(Boolean)
  if (!first) return "?"
  return (second ? first[0] + second[0] : first.slice(0, 2)).toUpperCase()
}
