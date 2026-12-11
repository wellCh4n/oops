"use client"

import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { useLanguage } from "@/contexts/language-context"
import { CodeBlock } from "./code-block"
import { DocParagraph } from "./doc-layout"

export function McpClientTabs() {
  const { t } = useLanguage()

  return (
    <Tabs defaultValue="claude-code" className="gap-3">
      <TabsList className="flex-wrap h-auto">
        <TabsTrigger value="claude-code">Claude Code</TabsTrigger>
        <TabsTrigger value="cursor">Cursor</TabsTrigger>
        <TabsTrigger value="codex">Codex</TabsTrigger>
        <TabsTrigger value="vscode">VS Code</TabsTrigger>
        <TabsTrigger value="generic">{t("doc.mcp.clients.generic.tab")}</TabsTrigger>
      </TabsList>

      <TabsContent value="claude-code" className="space-y-3">
        <DocParagraph textKey="doc.mcp.clients.claudeCode.cli" />
        <CodeBlock language="bash">{`claude mcp add --transport http oops https://oops.example.com/mcp \\
  --header "Authorization: Bearer $OOPS_TOKEN"`}</CodeBlock>
        <DocParagraph textKey="doc.mcp.clients.claudeCode.json" />
        <CodeBlock language="json">{`{
  "mcpServers": {
    "oops": {
      "type": "http",
      "url": "https://oops.example.com/mcp",
      "headers": {
        "Authorization": "Bearer $OOPS_TOKEN"
      }
    }
  }
}`}</CodeBlock>
      </TabsContent>

      <TabsContent value="cursor" className="space-y-3">
        <DocParagraph textKey="doc.mcp.clients.cursor.desc" />
        <CodeBlock language="json">{`{
  "mcpServers": {
    "oops": {
      "url": "https://oops.example.com/mcp",
      "headers": {
        "Authorization": "Bearer $OOPS_TOKEN"
      }
    }
  }
}`}</CodeBlock>
      </TabsContent>

      <TabsContent value="codex" className="space-y-3">
        <DocParagraph textKey="doc.mcp.clients.codex.desc" />
        <CodeBlock language="toml">{`[mcp_servers.oops]
url = "https://oops.example.com/mcp"
http_headers = { "Authorization" = "Bearer $OOPS_TOKEN" }`}</CodeBlock>
        <DocParagraph textKey="doc.mcp.clients.codex.envTip" />
      </TabsContent>

      <TabsContent value="vscode" className="space-y-3">
        <DocParagraph textKey="doc.mcp.clients.vscode.desc" />
        <CodeBlock language="json">{`{
  "servers": {
    "oops": {
      "type": "http",
      "url": "https://oops.example.com/mcp",
      "headers": {
        "Authorization": "Bearer $OOPS_TOKEN"
      }
    }
  }
}`}</CodeBlock>
      </TabsContent>

      <TabsContent value="generic" className="space-y-3">
        <DocParagraph textKey="doc.mcp.clients.generic.desc" />
        <CodeBlock language="json">{`{
  "mcpServers": {
    "oops": {
      "type": "streamable-http",
      "url": "https://oops.example.com/mcp",
      "headers": {
        "Authorization": "Bearer $OOPS_TOKEN"
      }
    }
  }
}`}</CodeBlock>
      </TabsContent>
    </Tabs>
  )
}
