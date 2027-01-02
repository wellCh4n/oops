package config

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConvertLegacyYAMLToTOML converts a legacy OOPS application.yml (either the Go YAML
// layout under `oops:` or a legacy Spring Boot YAML using `spring.datasource.*`) into
// a strict, flat snake_case config.toml.
//
// Environment placeholders (${VAR:default}) are preserved verbatim rather than expanded.
// Any unrecognized or ignored YAML keys are returned in warnings.
func ConvertLegacyYAMLToTOML(raw []byte) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("parse yaml: %w", err)
	}

	root := unwrapDocumentNode(&doc)
	if root == nil {
		return []byte{}, nil, nil
	}
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("expected top-level YAML mapping, got kind %d", root.Kind)
	}

	var warnings []string
	collectUnknownYAMLKeys(root, "", legacyYAMLSchema, &warnings)

	// Decode strongly-typed values using the same legacy struct definitions without defaults
	// so we can combine typed values with exact presence checks from the YAML AST.
	var legacy legacyYAMLConfig
	if err := yaml.Unmarshal(raw, &legacy); err != nil {
		return nil, nil, fmt.Errorf("decode legacy yaml: %w", err)
	}

	var out bytes.Buffer
	writeSection := func(header string, fields []tomlKV) {
		if len(fields) == 0 {
			return
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString("[" + header + "]\n")
		for _, kv := range fields {
			out.WriteString(kv.key)
			out.WriteString(" = ")
			out.WriteString(kv.val)
			out.WriteByte('\n')
		}
	}

	// [server]
	if n := lookupYAMLNode(root, "server"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "port") {
			fields = append(fields, tomlKV{"port", strconv.Itoa(legacy.Server.Port)})
		}
		writeSection("server", fields)
	}

	// [logging]
	if n := lookupYAMLNode(root, "logging"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "level") {
			fields = append(fields, tomlKV{"level", formatTOMLString(legacy.Logging.Level)})
		}
		if hasNonNullKey(n, "format") {
			fields = append(fields, tomlKV{"format", formatTOMLString(legacy.Logging.Format)})
		}
		writeSection("logging", fields)
	}

	// [database] (and legacy spring.datasource conversion)
	{
		dbNode := lookupYAMLNode(root, "database")
		springDSNode := lookupYAMLNode(root, "spring", "datasource")
		var fields []tomlKV

		hasNativeDSN := hasNonNullKey(dbNode, "dsn") && strings.TrimSpace(legacy.Database.DSN) != ""
		hasLegacyJDBC := hasNonNullKey(springDSNode, "url") && strings.TrimSpace(legacy.Spring.Datasource.URL) != ""

		switch {
		case hasNativeDSN:
			fields = append(fields, tomlKV{"dsn", formatTOMLString(legacy.Database.DSN)})
			if hasLegacyJDBC {
				warnings = append(warnings, `ignored legacy "spring.datasource" because "database.dsn" is already set`)
			}
		case hasLegacyJDBC:
			dsn, err := convertLegacyJDBCURLToDSN(
				strings.TrimSpace(legacy.Spring.Datasource.URL),
				legacy.Spring.Datasource.Username,
				legacy.Spring.Datasource.Password,
			)
			if err != nil {
				return nil, warnings, fmt.Errorf("convert spring.datasource.url: %w", err)
			}
			fields = append(fields, tomlKV{"dsn", formatTOMLString(dsn)})
			warnings = append(warnings, `converted legacy "spring.datasource" to "database.dsn"`)
		case hasNonNullKey(dbNode, "dsn"):
			fields = append(fields, tomlKV{"dsn", formatTOMLString(legacy.Database.DSN)})
		}

		if hasNonNullKey(dbNode, "max-open-conns") {
			fields = append(fields, tomlKV{"max_open_conns", strconv.Itoa(legacy.Database.MaxOpenConns)})
		}
		if hasNonNullKey(dbNode, "max-idle-conns") {
			fields = append(fields, tomlKV{"max_idle_conns", strconv.Itoa(legacy.Database.MaxIdleConns)})
		}
		if hasNonNullKey(dbNode, "conn-max-lifetime") {
			fields = append(fields, tomlKV{"conn_max_lifetime", formatTOMLString(legacy.Database.ConnMaxLifetime)})
		}
		writeSection("database", fields)
	}

	oopsNode := lookupYAMLNode(root, "oops")

	// [admin]
	if n := lookupYAMLNode(oopsNode, "admin"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "password") {
			fields = append(fields, tomlKV{"password", formatTOMLString(legacy.Oops.Admin.Password)})
		}
		writeSection("admin", fields)
	}

	// [jwt]
	if n := lookupYAMLNode(oopsNode, "jwt"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "secret") {
			fields = append(fields, tomlKV{"secret", formatTOMLString(legacy.Oops.JWT.Secret)})
		}
		if hasNonNullKey(n, "expiration") {
			fields = append(fields, tomlKV{"expiration", strconv.FormatInt(legacy.Oops.JWT.Expiration, 10)})
		}
		writeSection("jwt", fields)
	}

	// [crypto]
	if n := lookupYAMLNode(oopsNode, "crypto"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "secret-key") {
			fields = append(fields, tomlKV{"secret_key", formatTOMLString(legacy.Oops.Crypto.SecretKey)})
		}
		writeSection("crypto", fields)
	}

	// [ingress]
	if n := lookupYAMLNode(oopsNode, "ingress"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "cert-resolver") {
			fields = append(fields, tomlKV{"cert_resolver", formatTOMLString(legacy.Oops.Ingress.CertResolver)})
		}
		writeSection("ingress", fields)
	}

	// [pipeline.image] & [pipeline.image.registry_mirrors]
	if n := lookupYAMLNode(oopsNode, "pipeline", "image"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "clone") {
			fields = append(fields, tomlKV{"clone", formatTOMLString(legacy.Oops.Pipeline.Image.Clone)})
		}
		if hasNonNullKey(n, "zip") {
			fields = append(fields, tomlKV{"zip", formatTOMLString(legacy.Oops.Pipeline.Image.Zip)})
		}
		if hasNonNullKey(n, "push") {
			fields = append(fields, tomlKV{"push", formatTOMLString(legacy.Oops.Pipeline.Image.Push)})
		}
		if hasNonNullKey(n, "unzip-excludes") {
			fields = append(fields, tomlKV{"unzip_excludes", formatTOMLStringArray(legacy.Oops.Pipeline.Image.UnzipExcludes)})
		}
		writeSection("pipeline.image", fields)

		if hasNonNullKey(n, "registry-mirrors") && len(legacy.Oops.Pipeline.Image.RegistryMirrors) > 0 {
			keys := make([]string, 0, len(legacy.Oops.Pipeline.Image.RegistryMirrors))
			for k := range legacy.Oops.Pipeline.Image.RegistryMirrors {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			mirrorFields := make([]tomlKV, 0, len(keys))
			for _, k := range keys {
				mirrorFields = append(mirrorFields, tomlKV{
					formatTOMLKey(k),
					formatTOMLString(legacy.Oops.Pipeline.Image.RegistryMirrors[k]),
				})
			}
			writeSection("pipeline.image.registry_mirrors", mirrorFields)
		}
	}

	// [pipeline.cache]
	if n := lookupYAMLNode(oopsNode, "pipeline", "cache"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "enabled") {
			fields = append(fields, tomlKV{"enabled", strconv.FormatBool(legacy.Oops.Pipeline.Cache.Enabled)})
		}
		if hasNonNullKey(n, "repository") {
			fields = append(fields, tomlKV{"repository", formatTOMLString(legacy.Oops.Pipeline.Cache.Repository)})
		}
		if hasNonNullKey(n, "ttl") {
			fields = append(fields, tomlKV{"ttl", formatTOMLString(legacy.Oops.Pipeline.Cache.TTL)})
		}
		writeSection("pipeline.cache", fields)
	}

	// [metrics.history] & [metrics.history.backend]
	if n := lookupYAMLNode(oopsNode, "metrics", "history"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "interval-seconds") {
			fields = append(fields, tomlKV{"interval_seconds", strconv.Itoa(legacy.Oops.Metrics.History.IntervalSeconds)})
		}
		if hasNonNullKey(n, "max-range-hours") {
			fields = append(fields, tomlKV{"max_range_hours", strconv.Itoa(legacy.Oops.Metrics.History.MaxRangeHours)})
		}
		writeSection("metrics.history", fields)

		if bn := lookupYAMLNode(n, "backend"); bn != nil {
			var bFields []tomlKV
			if hasNonNullKey(bn, "namespace") {
				bFields = append(bFields, tomlKV{"namespace", formatTOMLString(legacy.Oops.Metrics.History.Backend.Namespace)})
			}
			if hasNonNullKey(bn, "service-name") {
				bFields = append(bFields, tomlKV{"service_name", formatTOMLString(legacy.Oops.Metrics.History.Backend.ServiceName)})
			}
			if hasNonNullKey(bn, "port") {
				bFields = append(bFields, tomlKV{"port", strconv.Itoa(legacy.Oops.Metrics.History.Backend.Port)})
			}
			writeSection("metrics.history.backend", bFields)
		}
	}

	// [metrics.alert], [metrics.alert.cpu], [metrics.alert.memory]
	if n := lookupYAMLNode(oopsNode, "metrics", "alert"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "enabled") {
			fields = append(fields, tomlKV{"enabled", strconv.FormatBool(legacy.Oops.Metrics.Alert.Enabled)})
		}
		if hasNonNullKey(n, "repeat-interval-minutes") {
			fields = append(fields, tomlKV{"repeat_interval_minutes", strconv.Itoa(legacy.Oops.Metrics.Alert.RepeatIntervalMinutes)})
		}
		writeSection("metrics.alert", fields)

		if cn := lookupYAMLNode(n, "cpu"); cn != nil {
			var cFields []tomlKV
			if hasNonNullKey(cn, "threshold-percent") {
				cFields = append(cFields, tomlKV{"threshold_percent", strconv.Itoa(legacy.Oops.Metrics.Alert.CPU.ThresholdPercent)})
			}
			if hasNonNullKey(cn, "sustained-minutes") {
				cFields = append(cFields, tomlKV{"sustained_minutes", strconv.Itoa(legacy.Oops.Metrics.Alert.CPU.SustainedMinutes)})
			}
			writeSection("metrics.alert.cpu", cFields)
		}

		if mn := lookupYAMLNode(n, "memory"); mn != nil {
			var mFields []tomlKV
			if hasNonNullKey(mn, "threshold-percent") {
				mFields = append(mFields, tomlKV{"threshold_percent", strconv.Itoa(legacy.Oops.Metrics.Alert.Memory.ThresholdPercent)})
			}
			if hasNonNullKey(mn, "sustained-minutes") {
				mFields = append(mFields, tomlKV{"sustained_minutes", strconv.Itoa(legacy.Oops.Metrics.Alert.Memory.SustainedMinutes)})
			}
			writeSection("metrics.alert.memory", mFields)
		}
	}

	// [pod_filesystem]
	if n := lookupYAMLNode(oopsNode, "pod-filesystem"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "max-download-size-bytes") {
			fields = append(fields, tomlKV{"max_download_size_bytes", strconv.FormatInt(legacy.Oops.PodFilesystem.MaxDownloadSizeBytes, 10)})
		}
		if hasNonNullKey(n, "max-upload-size-bytes") {
			fields = append(fields, tomlKV{"max_upload_size_bytes", strconv.FormatInt(legacy.Oops.PodFilesystem.MaxUploadSizeBytes, 10)})
		}
		if hasNonNullKey(n, "max-edit-size-bytes") {
			fields = append(fields, tomlKV{"max_edit_size_bytes", strconv.FormatInt(legacy.Oops.PodFilesystem.MaxEditSizeBytes, 10)})
		}
		writeSection("pod_filesystem", fields)
	}

	// [feishu]
	if n := lookupYAMLNode(oopsNode, "feishu"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "enabled") {
			fields = append(fields, tomlKV{"enabled", strconv.FormatBool(legacy.Oops.Feishu.Enabled)})
		}
		if hasNonNullKey(n, "app-id") {
			fields = append(fields, tomlKV{"app_id", formatTOMLString(legacy.Oops.Feishu.AppID)})
		}
		if hasNonNullKey(n, "app-secret") {
			fields = append(fields, tomlKV{"app_secret", formatTOMLString(legacy.Oops.Feishu.AppSecret)})
		}
		if hasNonNullKey(n, "redirect-uri") {
			fields = append(fields, tomlKV{"redirect_uri", formatTOMLString(legacy.Oops.Feishu.RedirectURI)})
		}
		if hasNonNullKey(n, "sync-user-deactivation") {
			fields = append(fields, tomlKV{"sync_user_deactivation", strconv.FormatBool(legacy.Oops.Feishu.SyncUserDeactivation)})
		}
		writeSection("feishu", fields)
	}

	// [ide]
	if n := lookupYAMLNode(oopsNode, "ide"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "enabled") {
			fields = append(fields, tomlKV{"enabled", strconv.FormatBool(legacy.Oops.IDE.Enabled)})
		}
		if hasNonNullKey(n, "https") {
			fields = append(fields, tomlKV{"https", strconv.FormatBool(legacy.Oops.IDE.HTTPS)})
		}
		if hasNonNullKey(n, "domain") {
			fields = append(fields, tomlKV{"domain", formatTOMLString(legacy.Oops.IDE.Domain)})
		}
		if hasNonNullKey(n, "image") {
			fields = append(fields, tomlKV{"image", formatTOMLString(legacy.Oops.IDE.Image)})
		}
		hasList := hasNonNullKey(n, "middlewares")
		hasLegacyAlias := hasNonNullKey(n, "middleware")
		switch {
		case hasList:
			fields = append(fields, tomlKV{"middlewares", formatTOMLStringArray(legacy.Oops.IDE.Middlewares)})
			if hasLegacyAlias {
				warnings = append(warnings, `ignored legacy "oops.ide.middleware" because "oops.ide.middlewares" is already set`)
			}
		case hasLegacyAlias:
			resolved := legacy.Oops.IDE.ResolvedMiddlewares()
			fields = append(fields, tomlKV{"middlewares", formatTOMLStringArray(resolved)})
			warnings = append(warnings, `converted legacy "oops.ide.middleware" to "ide.middlewares"`)
		}
		writeSection("ide", fields)
	}

	// [object_storage]
	if n := lookupYAMLNode(oopsNode, "object-storage"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "enabled") {
			fields = append(fields, tomlKV{"enabled", strconv.FormatBool(legacy.Oops.ObjectStorage.Enabled)})
		}
		if hasNonNullKey(n, "endpoint") {
			fields = append(fields, tomlKV{"endpoint", formatTOMLString(legacy.Oops.ObjectStorage.Endpoint)})
		}
		if hasNonNullKey(n, "region") {
			fields = append(fields, tomlKV{"region", formatTOMLString(legacy.Oops.ObjectStorage.Region)})
		}
		if hasNonNullKey(n, "bucket") {
			fields = append(fields, tomlKV{"bucket", formatTOMLString(legacy.Oops.ObjectStorage.Bucket)})
		}
		if hasNonNullKey(n, "access-key") {
			fields = append(fields, tomlKV{"access_key", formatTOMLString(legacy.Oops.ObjectStorage.AccessKey)})
		}
		if hasNonNullKey(n, "secret-key") {
			fields = append(fields, tomlKV{"secret_key", formatTOMLString(legacy.Oops.ObjectStorage.SecretKey)})
		}
		if hasNonNullKey(n, "path-style-access") {
			fields = append(fields, tomlKV{"path_style_access", strconv.FormatBool(legacy.Oops.ObjectStorage.PathStyleAccess)})
		}
		if hasNonNullKey(n, "key-prefix") {
			fields = append(fields, tomlKV{"key_prefix", formatTOMLString(legacy.Oops.ObjectStorage.KeyPrefix)})
		}
		if hasNonNullKey(n, "asset-key-prefix") {
			fields = append(fields, tomlKV{"asset_key_prefix", formatTOMLString(legacy.Oops.ObjectStorage.AssetKeyPrefix)})
		}
		if hasNonNullKey(n, "asset-base-url") {
			fields = append(fields, tomlKV{"asset_base_url", formatTOMLString(legacy.Oops.ObjectStorage.AssetBaseURL)})
		}
		if hasNonNullKey(n, "upload-url-expiration-seconds") {
			fields = append(fields, tomlKV{"upload_url_expiration_seconds", strconv.FormatInt(legacy.Oops.ObjectStorage.UploadURLExpirationSeconds, 10)})
		}
		if hasNonNullKey(n, "download-url-expiration-seconds") {
			fields = append(fields, tomlKV{"download_url_expiration_seconds", strconv.FormatInt(legacy.Oops.ObjectStorage.DownloadURLExpirationSeconds, 10)})
		}
		if hasNonNullKey(n, "max-file-size-bytes") {
			fields = append(fields, tomlKV{"max_file_size_bytes", strconv.FormatInt(legacy.Oops.ObjectStorage.MaxFileSizeBytes, 10)})
		}
		writeSection("object_storage", fields)
	}

	// [sandbox]
	if n := lookupYAMLNode(oopsNode, "sandbox"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "images") {
			fields = append(fields, tomlKV{"images", formatTOMLStringArray(legacy.Oops.Sandbox.Images)})
		}
		writeSection("sandbox", fields)
	}

	// [agent]
	if n := lookupYAMLNode(oopsNode, "agent"); n != nil {
		var fields []tomlKV
		if hasNonNullKey(n, "prompt") {
			fields = append(fields, tomlKV{"prompt", formatTOMLMultilineOrString(legacy.Oops.Agent.Prompt)})
		}
		writeSection("agent", fields)
	}

	result := out.Bytes()

	// Self-verify that the generated TOML parses cleanly under strict mode.
	if err := unmarshalStrictTOML(string(result), Defaults()); err != nil {
		return nil, warnings, fmt.Errorf("internal error: generated TOML failed strict validation: %w", err)
	}

	return result, warnings, nil
}

type tomlKV struct {
	key string
	val string
}

// schemaNode represents expected keys in legacy application.yml for unknown-key reporting.
// A nil children map means leaf value; a map with key "*" means arbitrary map keys (e.g. registry-mirrors).
type schemaNode map[string]schemaNode

var legacyYAMLSchema = schemaNode{
	"server": {
		"port": nil,
	},
	"logging": {
		"level":  nil,
		"format": nil,
	},
	"database": {
		"dsn":               nil,
		"max-open-conns":    nil,
		"max-idle-conns":    nil,
		"conn-max-lifetime": nil,
	},
	"spring": {
		"datasource": {
			"url":      nil,
			"username": nil,
			"password": nil,
		},
	},
	"oops": {
		"admin": {
			"password": nil,
		},
		"jwt": {
			"secret":     nil,
			"expiration": nil,
		},
		"crypto": {
			"secret-key": nil,
		},
		"ingress": {
			"cert-resolver": nil,
		},
		"pipeline": {
			"image": {
				"clone":            nil,
				"zip":              nil,
				"push":             nil,
				"registry-mirrors": {"*": nil},
				"unzip-excludes":   nil,
			},
			"cache": {
				"enabled":    nil,
				"repository": nil,
				"ttl":        nil,
			},
		},
		"metrics": {
			"history": {
				"interval-seconds": nil,
				"max-range-hours":  nil,
				"backend": {
					"namespace":    nil,
					"service-name": nil,
					"port":         nil,
				},
			},
			"alert": {
				"enabled":                 nil,
				"repeat-interval-minutes": nil,
				"cpu": {
					"threshold-percent": nil,
					"sustained-minutes": nil,
				},
				"memory": {
					"threshold-percent": nil,
					"sustained-minutes": nil,
				},
			},
		},
		"pod-filesystem": {
			"max-download-size-bytes": nil,
			"max-upload-size-bytes":   nil,
			"max-edit-size-bytes":     nil,
		},
		"feishu": {
			"enabled":                nil,
			"app-id":                 nil,
			"app-secret":             nil,
			"redirect-uri":           nil,
			"sync-user-deactivation": nil,
		},
		"ide": {
			"enabled":     nil,
			"https":       nil,
			"domain":      nil,
			"image":       nil,
			"middlewares": nil,
			"middleware":  nil,
		},
		"object-storage": {
			"enabled":                         nil,
			"endpoint":                        nil,
			"region":                          nil,
			"bucket":                          nil,
			"access-key":                      nil,
			"secret-key":                      nil,
			"path-style-access":               nil,
			"key-prefix":                      nil,
			"asset-key-prefix":                nil,
			"asset-base-url":                  nil,
			"upload-url-expiration-seconds":   nil,
			"download-url-expiration-seconds": nil,
			"max-file-size-bytes":             nil,
		},
		"sandbox": {
			"images": nil,
		},
		"agent": {
			"prompt": nil,
		},
	},
}

func collectUnknownYAMLKeys(node *yaml.Node, prefix string, schema schemaNode, warnings *[]string) {
	if node == nil || node.Kind != yaml.MappingNode || schema == nil {
		return
	}
	if _, wildcard := schema["*"]; wildcard {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k := node.Content[i].Value
		v := node.Content[i+1]
		fullKey := k
		if prefix != "" {
			fullKey = prefix + "." + k
		}
		childSchema, ok := schema[k]
		if !ok {
			*warnings = append(*warnings, fmt.Sprintf("ignored unsupported YAML key %q", fullKey))
			continue
		}
		if childSchema != nil && v.Kind == yaml.MappingNode {
			collectUnknownYAMLKeys(v, fullKey, childSchema, warnings)
		}
	}
}

func unwrapDocumentNode(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 {
		return nil
	}
	if doc.Kind == yaml.DocumentNode {
		return doc.Content[0]
	}
	return doc
}

func lookupYAMLNode(node *yaml.Node, keys ...string) *yaml.Node {
	cur := node
	for _, key := range keys {
		if cur == nil || cur.Kind != yaml.MappingNode {
			return nil
		}
		var found *yaml.Node
		for i := 0; i+1 < len(cur.Content); i += 2 {
			if cur.Content[i].Value == key {
				found = cur.Content[i+1]
				break
			}
		}
		if found == nil || found.Tag == "!!null" {
			return nil
		}
		cur = found
	}
	return cur
}

func hasNonNullKey(mapping *yaml.Node, key string) bool {
	return lookupYAMLNode(mapping, key) != nil
}

func convertLegacyJDBCURLToDSN(jdbcURL, username, password string) (string, error) {
	mysqlCfg, err := parseJDBCMySQLURL(jdbcURL, username, password)
	if err != nil {
		return "", err
	}
	return mysqlCfg.FormatDSN(), nil
}

func formatTOMLKey(k string) string {
	if k != "" && isBareTOMLKey(k) {
		return k
	}
	return formatTOMLString(k)
}

func isBareTOMLKey(k string) bool {
	for _, r := range k {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func formatTOMLString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func formatTOMLMultilineOrString(s string) string {
	if !strings.Contains(s, "\n") {
		return formatTOMLString(s)
	}
	if strings.Contains(s, `"""`) || strings.HasSuffix(s, `"`) || strings.ContainsAny(s, "\r\b\f") {
		return formatTOMLString(s)
	}
	for _, r := range s {
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			return formatTOMLString(s)
		}
	}
	var b strings.Builder
	b.WriteString("\"\"\"\n")
	b.WriteString(strings.ReplaceAll(s, `\`, `\\`))
	if !strings.HasSuffix(s, "\n") {
		b.WriteByte('\\')
		b.WriteByte('\n')
	}
	b.WriteString(`"""`)
	return b.String()
}

func formatTOMLStringArray(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	if len(items) <= 3 {
		quoted := make([]string, len(items))
		totalLen := 2
		for i, item := range items {
			quoted[i] = formatTOMLString(item)
			totalLen += len(quoted[i]) + 2
		}
		if totalLen <= 80 {
			return "[" + strings.Join(quoted, ", ") + "]"
		}
	}
	var b strings.Builder
	b.WriteString("[\n")
	for _, item := range items {
		b.WriteString("  ")
		b.WriteString(formatTOMLString(item))
		b.WriteString(",\n")
	}
	b.WriteByte(']')
	return b.String()
}
