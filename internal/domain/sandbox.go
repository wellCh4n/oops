package domain

import "time"

type SandboxInstanceStatus string

const (
	SandboxStatusPending     SandboxInstanceStatus = "PENDING"
	SandboxStatusRunning     SandboxInstanceStatus = "RUNNING"
	SandboxStatusFailed      SandboxInstanceStatus = "FAILED"
	SandboxStatusTerminating SandboxInstanceStatus = "TERMINATING"
)

type SandboxInstance struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Environment   string                `json:"environment"`
	Image         string                `json:"image"`
	Status        SandboxInstanceStatus `json:"status"`
	CreatedBy     string                `json:"createdBy"`
	CreatedByName string                `json:"createdByName"`
	CreatedAt     time.Time             `json:"createdAt"`
	CPURequest    string                `json:"cpuRequest"`
	CPULimit      string                `json:"cpuLimit"`
	MemoryRequest string                `json:"memoryRequest"`
	MemoryLimit   string                `json:"memoryLimit"`
}

type BuiltinSandboxRuntime struct {
	Key   string
	Image string
}

var builtinSandboxRuntimes = []BuiltinSandboxRuntime{
	{Key: "alpine-mate", Image: "linuxserver/webtop:alpine-mate"},
}

func BuiltinSandboxRuntimes() []BuiltinSandboxRuntime {
	out := make([]BuiltinSandboxRuntime, len(builtinSandboxRuntimes))
	copy(out, builtinSandboxRuntimes)
	return out
}

func FindBuiltinSandboxRuntime(key string) (BuiltinSandboxRuntime, bool) {
	for _, item := range builtinSandboxRuntimes {
		if item.Key == key {
			return item, true
		}
	}
	return BuiltinSandboxRuntime{}, false
}
