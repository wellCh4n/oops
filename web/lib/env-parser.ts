export interface ConfigMapEntry {
  key: string
  value: string
  mounted?: boolean
  mountPath?: string | null
  group?: string | null
  comment?: string | null
}

// Parses .env format content. Two comment markers are recognized in addition to plain comments:
//   ## group: xxx  -- switches the current group for all following entries (blank name resets to ungrouped)
//   # comment      -- attached to the entry that immediately follows; cleared by a blank line or a new entry
export function parseEnvContent(content: string): ConfigMapEntry[] {
  const lines = content.split(/\r?\n/)
  const entries: ConfigMapEntry[] = []
  let currentGroup = ""
  let pendingComment = ""

  for (const line of lines) {
    const trimmed = line.trim()

    // A blank line breaks the association between a comment and the next entry.
    if (!trimmed) {
      pendingComment = ""
      continue
    }

    if (trimmed.startsWith("#")) {
      const groupMarker = trimmed.match(/^##\s*group\s*:\s*(.*)$/i)
      if (groupMarker) {
        currentGroup = groupMarker[1].trim()
        pendingComment = ""
      } else {
        // A plain comment attaches to the next key; consecutive comment lines merge into one.
        const commentText = trimmed.replace(/^#+\s?/, "")
        pendingComment = pendingComment ? `${pendingComment} ${commentText}` : commentText
      }
      continue
    }

    // Parse KEY=VALUE format
    const equalIndex = trimmed.indexOf("=")
    if (equalIndex === -1) {
      // No "=", import key only
      if (trimmed.match(/^[A-Za-z_][A-Za-z0-9_]*$/)) {
        entries.push({ key: trimmed, value: "", group: currentGroup, comment: pendingComment })
        pendingComment = ""
      }
      continue
    }

    const key = trimmed.substring(0, equalIndex).trim()
    let value = trimmed.substring(equalIndex + 1).trim()

    // Strip surrounding quotes
    if ((value.startsWith('"') && value.endsWith('"')) ||
        (value.startsWith("'") && value.endsWith("'"))) {
      value = value.slice(1, -1)
    }

    if (key) {
      entries.push({ key, value, group: currentGroup, comment: pendingComment })
      pendingComment = ""
    }
  }

  return entries
}
