export interface DocTopic {
  id: string
  href: string
  titleKey: string
}

export const DOC_TOPICS: DocTopic[] = [
  { id: "authentication", href: "/help/docs/authentication", titleKey: "doc.authentication.title" },
  { id: "discovery", href: "/help/docs/discovery", titleKey: "doc.discovery.title" },
  { id: "applications", href: "/help/docs/applications", titleKey: "doc.applications.title" },
  { id: "pipelines", href: "/help/docs/pipelines", titleKey: "doc.pipelines.title" },
  { id: "deployments", href: "/help/docs/deployments", titleKey: "doc.deployments.title" },
  { id: "configmaps", href: "/help/docs/configmaps", titleKey: "doc.configmaps.title" },
  { id: "sandbox", href: "/help/docs/sandbox", titleKey: "doc.sandbox.title" },
]

export const MCP_TOPICS: DocTopic[] = [
  { id: "overview", href: "/help/mcp/overview", titleKey: "doc.mcp.overview.title" },
  { id: "clients", href: "/help/mcp/clients", titleKey: "doc.mcp.clients.title" },
  { id: "tools", href: "/help/mcp/tools", titleKey: "doc.mcp.tools.title" },
  { id: "verify", href: "/help/mcp/verify", titleKey: "doc.mcp.verify.title" },
]
