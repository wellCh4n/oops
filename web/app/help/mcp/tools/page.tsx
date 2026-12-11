import { DocLayout, DocParagraph, DocSection } from "@/components/doc/doc-layout"
import { MCP_TOPICS } from "@/components/doc/doc-topics"
import { FieldTable } from "@/components/doc/field-table"

const TOOL_HEADERS: [string, string, string] = [
  "doc.mcp.tools.col.name",
  "doc.mcp.tools.col.mode",
  "doc.description",
]

export default function McpToolsDocPage() {
  return (
    <DocLayout
      titleKey="doc.mcp.tools.title"
      pageTitleKey="doc.mcp.title"
      topics={MCP_TOPICS}
    >
      <DocParagraph textKey="doc.mcp.tools.p1" />

      <DocSection titleKey="doc.mcp.tools.discovery.title">
        <FieldTable
          headerKeys={TOOL_HEADERS}
          rows={[
            { name: "get_platform_context", type: "read", descriptionKey: "doc.mcp.tools.discovery.getPlatformContext" },
          ]}
        />
      </DocSection>

      <DocSection titleKey="doc.mcp.tools.applications.title">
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
      </DocSection>

      <DocSection titleKey="doc.mcp.tools.configmaps.title">
        <FieldTable
          headerKeys={TOOL_HEADERS}
          rows={[
            { name: "get_application_config_items", type: "read", descriptionKey: "doc.mcp.tools.configmaps.getItems" },
            { name: "update_application_config_items", type: "write", descriptionKey: "doc.mcp.tools.configmaps.updateItems" },
          ]}
        />
      </DocSection>

      <DocSection titleKey="doc.mcp.tools.deployments.title">
        <FieldTable
          headerKeys={TOOL_HEADERS}
          rows={[
            { name: "prepare_zip_upload", type: "write", descriptionKey: "doc.mcp.tools.deployments.prepareZipUpload" },
            { name: "deploy_application", type: "write", descriptionKey: "doc.mcp.tools.deployments.deployApplication" },
          ]}
        />
      </DocSection>

      <DocSection titleKey="doc.mcp.tools.pipelines.title">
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
      </DocSection>
    </DocLayout>
  )
}
