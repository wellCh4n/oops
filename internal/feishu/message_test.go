package feishu

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/wellch4n/oops/internal/port"
)

func TestBuildCardFormatsHeaderFactsArtifactAndDetail(t *testing.T) {
	card := BuildCard(port.ExternalUserMessage{
		Title: "Deploy succeeded",
		Level: port.MessageLevelSuccess,
		Facts: []port.ExternalUserFact{
			{Label: "应用", Value: "api"},
			{Label: "环境", Value: ""},
		},
		Detail:   "rollout complete",
		Artifact: "registry.example/api:42",
	})

	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	encoded := string(raw)
	header := card["header"].(map[string]any)
	if header["template"] != "green" {
		t.Fatalf("template = %v", header["template"])
	}
	for _, needle := range []string{"Deploy succeeded", "**应用**", "api", "**环境**", "-", "**制品**", "registry.example/api:42", "**说明**", "rollout complete"} {
		if !strings.Contains(encoded, needle) {
			t.Fatalf("card missing %q: %s", needle, encoded)
		}
	}
}

func TestResolveTemplateByLevel(t *testing.T) {
	if resolveTemplate(port.MessageLevelError) != "red" {
		t.Fatal("error template")
	}
	if resolveTemplate(port.MessageLevelWarning) != "orange" {
		t.Fatal("warning template")
	}
	if resolveTemplate(port.MessageLevelNeutral) != "grey" {
		t.Fatal("neutral template")
	}
	if resolveTemplate(port.MessageLevelInfo) != "blue" {
		t.Fatal("info template")
	}
}
