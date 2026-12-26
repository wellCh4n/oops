import assert from "node:assert/strict"
import { describe, it } from "node:test"
import { APP_ICON_CATEGORIES, isValidAppIcon, normalizeAppIcon } from "./app-icons"

describe("app-icons", () => {
  it("contains only unique, valid preset emojis", () => {
    const seen = new Set<string>()
    for (const category of APP_ICON_CATEGORIES) {
      for (const emoji of category.emojis) {
        assert.equal(seen.has(emoji), false, `duplicate preset emoji: ${emoji}`)
        seen.add(emoji)
        assert.equal(isValidAppIcon(emoji), true, `invalid preset emoji: ${emoji}`)
      }
    }
    assert.ok(seen.size >= 150)
  })

  it("accepts arbitrary single emojis including ZWJ, skin tones, flags, and keycaps", () => {
    for (const emoji of [
      "🚀",
      "⚙️",
      "❤️‍🔥",
      "👨‍💻",
      "👨‍👩‍👧‍👦",
      "👩🏽‍❤️‍💋‍👨🏻",
      "🇨🇳",
      "🏴󠁧󠁢󠁥󠁮󠁧󠁿",
      "1️⃣",
      "#️⃣",
      "👍🏽",
      "🥝",
    ]) {
      assert.equal(normalizeAppIcon(`  ${emoji}  `), emoji, emoji)
    }
  })

  it("rejects blank values, plain text, and multi-emoji strings", () => {
    for (const invalid of [
      null,
      undefined,
      "",
      "   ",
      "a",
      "1",
      "#",
      "rocket",
      "应用",
      "★",
      "🚀🔥",
      "🇨🇳🇺🇸",
      "a🚀",
      "🚀a",
    ]) {
      assert.equal(normalizeAppIcon(invalid), undefined, String(invalid))
    }
  })
})
