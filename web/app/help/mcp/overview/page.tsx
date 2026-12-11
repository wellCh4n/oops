import { DocLayout, DocList, DocParagraph, DocSection } from "@/components/doc/doc-layout"
import { MCP_TOPICS } from "@/components/doc/doc-topics"
import { McpConnectionCard } from "@/components/doc/mcp-connection-card"

export default function McpOverviewDocPage() {
  return (
    <DocLayout
      titleKey="doc.mcp.overview.title"
      pageTitleKey="doc.mcp.title"
      topics={MCP_TOPICS}
    >
      <DocSection titleKey="doc.mcp.overview.connection.title">
        <DocParagraph textKey="doc.mcp.overview.p1" />
        <McpConnectionCard />
        <DocParagraph textKey="doc.mcp.overview.p2" />
      </DocSection>

      <DocSection titleKey="doc.mcp.notes.title">
        <DocList
          itemKeys={[
            "doc.mcp.notes.li1",
            "doc.mcp.notes.li2",
            "doc.mcp.notes.li3",
            "doc.mcp.notes.li4",
            "doc.mcp.notes.li5",
          ]}
        />
      </DocSection>
    </DocLayout>
  )
}
