import { DocLayout, DocParagraph, DocSection } from "@/components/doc/doc-layout"
import { MCP_TOPICS } from "@/components/doc/doc-topics"
import { McpClientTabs } from "@/components/doc/mcp-client-tabs"

export default function McpClientsDocPage() {
  return (
    <DocLayout
      titleKey="doc.mcp.clients.title"
      pageTitleKey="doc.mcp.title"
      topics={MCP_TOPICS}
    >
      <DocSection titleKey="doc.mcp.clients.setup.title">
        <DocParagraph textKey="doc.mcp.clients.p1" />
        <McpClientTabs />
      </DocSection>

      <DocSection titleKey="doc.mcp.clients.security.title">
        <DocParagraph textKey="doc.mcp.clients.securityTip" />
      </DocSection>
    </DocLayout>
  )
}
