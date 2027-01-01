import { Terminal, type ITheme } from "@xterm/xterm"
import { FitAddon } from "@xterm/addon-fit"
import { WebLinksAddon } from "@xterm/addon-web-links"

export type TerminalConnectionStatus = "connecting" | "connected" | "disconnected"

export const TERMINAL_THEMES = {
  dark: {
    background: "#000000",
    foreground: "#e5e5e5",
    cursor: "#e5e5e5",
    cursorAccent: "#000000",
    selectionBackground: "#3a3d41",
  },
  light: {
    background: "#ffffff",
    foreground: "#1f1f1f",
    cursor: "#1f1f1f",
    cursorAccent: "#ffffff",
    selectionBackground: "#cfe5ff",
  },
} as const satisfies Record<"dark" | "light", ITheme>

export function getTerminalTheme(resolvedTheme?: string) {
  return resolvedTheme === "light" ? TERMINAL_THEMES.light : TERMINAL_THEMES.dark
}

export interface TerminalSessionOptions {
  container: HTMLElement
  wsUrl: string
  theme: ITheme
  onStatusChange: (status: TerminalConnectionStatus) => void
}

export interface TerminalSessionHandle {
  focus: () => void
  setTheme: (theme: ITheme) => void
  dispose: () => void
}

export function mountTerminalSession({
  container,
  wsUrl,
  theme,
  onStatusChange,
}: TerminalSessionOptions): TerminalSessionHandle {
  const term = new Terminal({
    cursorBlink: true,
    fontSize: 14,
    fontFamily: 'Menlo, Monaco, "Courier New", monospace',
    theme,
  })

  const fitAddon = new FitAddon()
  const webLinksAddon = new WebLinksAddon()

  term.loadAddon(fitAddon)
  term.loadAddon(webLinksAddon)
  term.open(container)

  let disposed = false
  let ws: WebSocket | null = null

  const fitSafely = (label?: string) => {
    if (disposed || !container.isConnected) return
    try {
      fitAddon.fit()
    } catch (error) {
      if (label) {
        console.warn(`${label} fit failed:`, error)
      }
    }
  }

  // Use a small timeout to ensure layout is computed before fitting
  const initialFitTimeout = setTimeout(() => fitSafely("Initial"), 100)

  const handleResize = () => fitSafely("Resize")
  window.addEventListener("resize", handleResize)

  term.focus()

  // Use a small timeout to prevent double connection in React Strict Mode
  const connectTimeout = setTimeout(() => {
    if (disposed) return
    ws = new WebSocket(wsUrl)
    ws.binaryType = "arraybuffer"

    ws.onopen = () => {
      if (disposed) return
      onStatusChange("connected")
      term.focus()
      fitSafely()
    }

    ws.onmessage = (event) => {
      if (disposed) return
      try {
        if (typeof event.data === "string") {
          term.write(event.data)
        } else {
          term.write(new Uint8Array(event.data))
        }
      } catch (error) {
        console.error("Terminal write error:", error)
      }
    }

    ws.onclose = () => {
      if (disposed) return
      onStatusChange("disconnected")
      try {
        term.write("\r\n\x1b[31mConnection closed\x1b[0m\r\n")
      } catch {}
    }

    ws.onerror = (error) => {
      console.error("WebSocket error:", error)
      if (!disposed) {
        try {
          term.write("\r\n\x1b[31mConnection error\x1b[0m\r\n")
        } catch {}
      }
    }
  }, 100)

  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(data)
    }
  })

  return {
    focus: () => {
      if (!disposed) {
        term.focus()
      }
    },
    setTheme: (nextTheme: ITheme) => {
      if (!disposed) {
        term.options.theme = nextTheme
      }
    },
    dispose: () => {
      disposed = true
      clearTimeout(initialFitTimeout)
      clearTimeout(connectTimeout)
      window.removeEventListener("resize", handleResize)
      if (ws) {
        ws.close()
      }
      term.dispose()
    },
  }
}
