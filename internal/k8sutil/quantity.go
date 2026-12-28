package k8sutil

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	quantityPattern    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*([A-Za-z]*)$`)
	plainNumberPattern = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)
)

const bytesPerMiB = 1024.0 * 1024.0

var unitMultipliers = map[string]float64{
	"":   1.0,
	"n":  1e-9,
	"u":  1e-6,
	"m":  1e-3,
	"k":  1e3,
	"K":  1e3,
	"M":  1e6,
	"G":  1e9,
	"T":  1e12,
	"P":  1e15,
	"E":  1e18,
	"Ki": 1024.0,
	"Mi": 1024.0 * 1024.0,
	"Gi": 1024.0 * 1024.0 * 1024.0,
	"Ti": 1024.0 * 1024.0 * 1024.0 * 1024.0,
	"Pi": 1024.0 * 1024.0 * 1024.0 * 1024.0 * 1024.0,
	"Ei": 1024.0 * 1024.0 * 1024.0 * 1024.0 * 1024.0 * 1024.0,
}

func parseQuantity(raw string) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	matches := quantityPattern.FindStringSubmatch(trimmed)
	if len(matches) != 3 {
		return 0, false
	}
	mult, ok := unitMultipliers[matches[2]]
	if !ok {
		return 0, false
	}
	val, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0, false
	}
	return val * mult, true
}

// ToMillicores converts a CPU quantity string ("500m" -> 500, "2" -> 2000).
func ToMillicores(raw string) (int64, bool) {
	cores, ok := parseQuantity(raw)
	if !ok {
		return 0, false
	}
	return int64(math.Round(cores * 1000.0)), true
}

// ToBytes converts a Kubernetes quantity string ("512Mi" -> 536870912).
func ToBytes(raw string) (int64, bool) {
	val, ok := parseQuantity(raw)
	if !ok {
		return 0, false
	}
	return int64(math.Round(val)), true
}

// ToMemoryBytes converts a memory quantity to bytes. Bare numbers ("512") are interpreted as MiB.
func ToMemoryBytes(raw string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	if plainNumberPattern.MatchString(trimmed) {
		trimmed += "Mi"
	}
	return ToBytes(trimmed)
}

// ToMemoryMiB converts a memory quantity to whole MiB. Bare numbers ("512") are interpreted as MiB.
func ToMemoryMiB(raw string) (int64, bool) {
	bytesVal, ok := ToMemoryBytes(raw)
	if !ok {
		return 0, false
	}
	if bytesVal <= 0 {
		return 0, true
	}
	mib := int64(math.Round(float64(bytesVal) / bytesPerMiB))
	if mib == 0 {
		return 1, true
	}
	return mib, true
}

// SameCPU reports whether two CPU strings are both unset or represent the same millicores.
func SameCPU(left, right string) bool {
	a := strings.TrimSpace(left)
	b := strings.TrimSpace(right)
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	aMillis, aOK := ToMillicores(a)
	bMillis, bOK := ToMillicores(b)
	return aOK && bOK && aMillis == bMillis
}

// SameMemoryMiB reports whether two memory strings are both unset or represent the same MiB.
func SameMemoryMiB(left, right string) bool {
	a := strings.TrimSpace(left)
	b := strings.TrimSpace(right)
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	aMiB, aOK := ToMemoryMiB(a)
	bMiB, bOK := ToMemoryMiB(b)
	return aOK && bOK && aMiB == bMiB
}
