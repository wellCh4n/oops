import { CodeBlock } from "@/components/doc/code-block"
import { DocLayout, DocList, DocParagraph, DocSection, DocSubSection } from "@/components/doc/doc-layout"
import type { DocTopic } from "@/components/doc/doc-topics"
import { FieldTable } from "@/components/doc/field-table"
import { McpClientTabs } from "@/components/doc/mcp-client-tabs"
import { McpConnectionCard } from "@/components/doc/mcp-connection-card"

const MCP_TOPICS: DocTopic[] = [
  { id: "overview", href: "#mcp-overview", titleKey: "doc.mcp.overview.title" },
  { id: "clients", href: "#mcp-clients", titleKey: "doc.mcp.clients.title" },
  { id: "tools", href: "#mcp-tools", titleKey: "doc.mcp.tools.title" },
  { id: "verify", href: "#mcp-verify", titleKey: "doc.mcp.verify.title" },
  { id: "notes", href: "#mcp-notes", titleKey: "doc.mcp.notes.title" },
]

const TOOL_HEADERS: [string, string, string] = [
  "doc.mcp.tools.col.name",
  "doc.mcp.tools.col.mode",
  "doc.description",
]

export default function McpDocPage() {
  return (
    <DocLayout
      titleKey="doc.mcp.title"
      pageTitleKey="doc.mcp.title"
      topics={MCP_TOPICS}
    >
      <DocSection titleKey="doc.mcp.overview.title">
        <DocParagraph textKey="doc.mcp.overview.p1" />
        <McpConnectionCard />
        <DocParagraph textKey="doc.mcp.overview.p2" />
      </DocSection>

      <DocSection titleKey="doc.mcp.clients.title">
        <DocParagraph textKey="doc.mcp.clients.p1" />
        <McpClientTabs />
        <DocParagraph textKey="doc.mcp.clients.securityTip" />
      </DocSection>

      <DocSection titleKey="doc.mcp.tools.title">
        <DocParagraph textKey="doc.mcp.tools.p1" />

        <DocSubSection titleKey="doc.mcp.tools.discovery.title">
          <FieldTable
            headerKeys={TOOL_HEADERS}
            rows={[
              { name: "get_platform_context", type: "read", descriptionKey: "doc.mcp.tools.discovery.getPlatformContext" },
            ]}
          />
        </DocSubSection>

        <DocSubSection titleKey="doc.mcp.tools.applications.title">
          <FieldTable
            headerKeys={TOOL_HEADERS}
            rows={[
              { name: "list_applications", type: "read", descriptionKey: "doc.mcp.tools.applications.listApplications" },
              { name: "get_application_overview", type: "read", descriptionKey: "doc.mcp.tools.applications.getOverview" },
              { name: "create_application", type: "write", descriptionKey: "doc.mcp.tools.applications.create" },
              { name: "update_application_build", type: "write", descriptionKey: "doc.mcp.tools.applications.updateBuild" },
              { name: "update_application_environments", type: "write", descriptionKey: "doc.mcp.tools.applications.updateEnvironments" },
              { name: "update_application_service", type: "write", descriptionKey: "doc.mcp.tools.applications.updateService" },
              { name: "update_application_runtime", type: "write", descriptionKey: "doc.mcp.tools.applications.updateRuntime" },
              { name: "get_application_status", type: "read", descriptionKey: "doc.mcp.tools.applications.getStatus" },
              { name: "get_pod_logs", type: "read", descriptionKey: "doc.mcp.tools.applications.getPodLogs" },
            ]}
          />
        </DocSubSection>

        <DocSubSection titleKey="doc.mcp.tools.configmaps.title">
          <FieldTable
            headerKeys={TOOL_HEADERS}
            rows={[
              { name: "get_application_config_items", type: "read", descriptionKey: "doc.mcp.tools.configmaps.getItems" },
              { name: "update_application_config_items", type: "write", descriptionKey: "doc.mcp.tools.configmaps.updateItems" },
            ]}
          />
        </DocSubSection>

        <DocSubSection titleKey="doc.mcp.tools.deployments.title">
          <FieldTable
            headerKeys={TOOL_HEADERS}
            rows={[
              { name: "prepare_zip_upload", type: "write", descriptionKey: "doc.mcp.tools.deployments.prepareZipUpload" },
              { name: "deploy_application", type: "write", descriptionKey: "doc.mcp.tools.deployments.deployApplication" },
            ]}
          />
        </DocSubSection>

        <DocSubSection titleKey="doc.mcp.tools.pipelines.title">
          <FieldTable
            headerKeys={TOOL_HEADERS}
            rows={[
              { name: "list_pipelines", type: "read", descriptionKey: "doc.mcp.tools.pipelines.listPipelines" },
              { name: "get_pipeline", type: "read", descriptionKey: "doc.mcp.tools.pipelines.getPipeline" },
              { name: "deploy_pipeline", type: "write", descriptionKey: "doc.mcp.tools.pipelines.deployPipeline" },
              { name: "rollback_pipeline", type: "write", descriptionKey: "doc.mcp.tools.pipelines.rollbackPipeline" },
              { name: "stop_pipeline", type: "write", descriptionKey: "doc.mcp.tools.pipelines.stopPipeline" },
            ]}
          />
        </DocSubSection>
      </DocSection>

      <DocSection titleKey="doc.mcp.verify.title">
        <DocParagraph textKey="doc.mcp.verify.p1" />
        <CodeBlock language="bash">{`curl -X POST 'https://oops.example.com/mcp' \\
  -H 'Authorization: Bearer $OOPS_TOKEN' \\
  -H 'Content-Type: application/json' \\
  -H 'Accept: application/json, text/event-stream' \\
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`}</CodeBlock>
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
