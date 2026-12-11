import { CodeBlock } from "@/components/doc/code-block"
import { DocLayout, DocParagraph, DocSection } from "@/components/doc/doc-layout"
import { MCP_TOPICS } from "@/components/doc/doc-topics"

export default function McpVerifyDocPage() {
  return (
    <DocLayout
      titleKey="doc.mcp.verify.title"
      pageTitleKey="doc.mcp.title"
      topics={MCP_TOPICS}
    >
      <DocSection titleKey="doc.mcp.verify.listTools.title">
        <DocParagraph textKey="doc.mcp.verify.p1" />
        <CodeBlock language="bash">{`curl -X POST 'https://oops.example.com/mcp' \\
  -H 'Authorization: Bearer $OOPS_TOKEN' \\
  -H 'Content-Type: application/json' \\
  -H 'Accept: application/json, text/event-stream' \\
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`}</CodeBlock>
      </DocSection>

      <DocSection titleKey="doc.mcp.verify.initialize.title">
        <DocParagraph textKey="doc.mcp.verify.initialize.p1" />
        <CodeBlock language="bash">{`curl -X POST 'https://oops.example.com/mcp' \\
  -H 'Authorization: Bearer $OOPS_TOKEN' \\
  -H 'Content-Type: application/json' \\
  -H 'Accept: application/json, text/event-stream' \\
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"curl","version":"1.0.0"}}}'`}</CodeBlock>
        <DocParagraph textKey="doc.mcp.verify.initialize.p2" />
        <CodeBlock language="json">{`{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2025-03-26",
    "serverInfo": {
      "name": "oops",
      "version": "1.0.0"
    },
    "capabilities": {
      "tools": {}
    }
  }
}`}</CodeBlock>
      </DocSection>
    </DocLayout>
  )
}
