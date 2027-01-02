{{/*
Expand the name of the chart.
*/}}
{{- define "oops.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "oops.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "oops.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "oops.labels" -}}
helm.sh/chart: {{ include "oops.chart" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/part-of: {{ include "oops.name" . }}
{{- end }}

{{/*
Component selector labels
*/}}
{{- define "oops.componentSelectorLabels" -}}
app.kubernetes.io/name: {{ include "oops.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/*
Component full labels
*/}}
{{- define "oops.componentLabels" -}}
{{ include "oops.labels" . }}
{{ include "oops.componentSelectorLabels" . }}
{{- end }}

{{/*
Component resource names
*/}}
{{- define "oops.backendName" -}}
{{- printf "%s-backend" (include "oops.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "oops.frontendName" -}}
{{- printf "%s-frontend" (include "oops.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "oops.proxyName" -}}
{{- include "oops.fullname" . }}
{{- end }}

{{- define "oops.mysqlName" -}}
{{- printf "%s-mysql" (include "oops.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "oops.configSecretName" -}}
{{- if .Values.config.existingSecret }}
{{- .Values.config.existingSecret }}
{{- else }}
{{- printf "%s-config" (include "oops.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{- define "oops.configSecretKey" -}}
{{- if .Values.config.existingSecret }}
{{- .Values.config.existingSecretKey | default "application.yml" }}
{{- else }}
{{- "config.toml" }}
{{- end }}
{{- end }}

{{- define "oops.configMountFileName" -}}
{{- $key := include "oops.configSecretKey" . -}}
{{- if or (hasSuffix ".yml" $key) (hasSuffix ".yaml" $key) -}}
application.yml
{{- else -}}
config.toml
{{- end -}}
{{- end }}

{{- define "oops.databaseDSN" -}}
{{- if .Values.mysql.enabled }}
{{- printf "%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&collation=utf8mb4_unicode_ci&parseTime=true&loc=Local" .Values.mysql.auth.username .Values.mysql.auth.password (include "oops.mysqlName" .) (int .Values.mysql.service.port) .Values.mysql.auth.database }}
{{- else }}
{{- required "externalDatabase.dsn is required when mysql.enabled is false (unless config.existingSecret is set)" .Values.externalDatabase.dsn }}
{{- end }}
{{- end }}
