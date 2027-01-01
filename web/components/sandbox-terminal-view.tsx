"use client"

import { useEffect, useRef } from "react"
import { useTheme } from "next-themes"
import "@xterm/xterm/css/xterm.css"
import { buildWebSocketUrl } from "@/lib/api/ws"
import {
    getTerminalTheme,
    mountTerminalSession,
    type TerminalConnectionStatus,
    type TerminalSessionHandle,
} from "@/lib/terminal-session"

interface SandboxTerminalViewProps {
    sandboxId: string
    onConnectionStatusChange?: (status: TerminalConnectionStatus) => void
}

export default function SandboxTerminalView({ sandboxId, onConnectionStatusChange }: SandboxTerminalViewProps) {
    const terminalRef = useRef<HTMLDivElement>(null)
    const sessionRef = useRef<TerminalSessionHandle | null>(null)
    const onConnectionStatusChangeRef = useRef(onConnectionStatusChange)
    const { resolvedTheme } = useTheme()
    const xtermTheme = getTerminalTheme(resolvedTheme)
    const xtermThemeRef = useRef(xtermTheme)

    useEffect(() => {
        onConnectionStatusChangeRef.current = onConnectionStatusChange
    }, [onConnectionStatusChange])

    useEffect(() => {
        xtermThemeRef.current = xtermTheme
        sessionRef.current?.setTheme(xtermTheme)
    }, [xtermTheme])

    useEffect(() => {
        if (!terminalRef.current) return

        const session = mountTerminalSession({
            container: terminalRef.current,
            wsUrl: buildWebSocketUrl(`/api/sandbox/instances/${sandboxId}/terminal`),
            theme: xtermThemeRef.current,
            onStatusChange: (status) => onConnectionStatusChangeRef.current?.(status),
        })
        sessionRef.current = session

        return () => {
            session.dispose()
            sessionRef.current = null
        }
    }, [sandboxId])

    const handleContainerClick = () => {
        sessionRef.current?.focus()
    }

    return (
        <div className="flex h-full min-h-0 flex-col">
            <div
                className="flex-1 min-h-0 p-4 overflow-hidden"
                style={{ backgroundColor: xtermTheme.background }}
            >
                <div
                    className="h-full w-full cursor-text"
                    ref={terminalRef}
                    role="presentation"
                    onClick={handleContainerClick}
                />
            </div>
        </div>
    )
}
