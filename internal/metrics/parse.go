package metrics

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
)

type prometheusResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []prometheusSeries `json:"result"`
	} `json:"data"`
}

type prometheusSeries struct {
	Metric map[string]string `json:"metric"`
	Values [][]any           `json:"values"`
	Value  []any             `json:"value"`
}

func parsePrometheusBody(body string) (*prometheusResponse, error) {
	var root prometheusResponse
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil, apperr.Wrap("Monitoring backend returned a malformed response", err)
	}
	if root.Status != "success" {
		errorText := root.Error
		if errorText == "" {
			errorText = "unknown error"
		}
		return nil, apperr.New("Monitoring query rejected: " + errorText)
	}
	return &root, nil
}

func jsonFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	case string:
		if strings.EqualFold(typed, "NaN") || strings.EqualFold(typed, "+Inf") || strings.EqualFold(typed, "-Inf") {
			return math.NaN(), true
		}
		parsed, err := strconv.ParseFloat(typed, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func metricLabel(metric map[string]string, key string) string {
	if metric == nil {
		return ""
	}
	return strings.TrimSpace(metric[key])
}
