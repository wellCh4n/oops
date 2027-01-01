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

interface TerminalViewProps {
    namespace: string
    name: string
    pod: string
    env: string
    onConnectionStatusChange?: (status: TerminalConnectionStatus) => void
}

export default function TerminalView({ namespace, name, pod, env, onConnectionStatusChange }: TerminalViewProps) {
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

        const wsUrl = buildWebSocketUrl(
            `/api/namespaces/${namespace}/applications/${name}/pods/${pod}/terminal?environment=${encodeURIComponent(env)}`
        )
        const session = mountTerminalSession({
            container: terminalRef.current,
            wsUrl,
            theme: xtermThemeRef.current,
            onStatusChange: (status) => onConnectionStatusChangeRef.current?.(status),
        })
        sessionRef.current = session

        return () => {
            session.dispose()
            sessionRef.current = null
        }
    }, [namespace, name, pod, env])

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
