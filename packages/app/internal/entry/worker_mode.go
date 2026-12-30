package entry

import (
	"errors"
	"fmt"
	"os"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type workerMode struct {
	Mode   string `json:"mode"`
	Source string `json:"source"`
	Audit  string `json:"audit"`
}

func selectWorkerMode() (workerMode, error) {
	mode, set := os.LookupEnv("FIREWEED_WORKER_MODE")
	if !set {
		return workerMode{Mode: "command", Source: "default"}, nil
	}
	if mode != "command" && mode != "delegate" {
		return workerMode{}, errors.New("Set FIREWEED_WORKER_MODE to command or delegate, or unset it for command workers.")
	}
	return workerMode{Mode: mode, Source: "environment"}, nil
}

// Report configuration only. The host supplies its capabilities at dispatch.
func (m workerMode) report(root string, approved *workflow.ApprovedSnapshot) response {
	var config map[string]any
	if approved != nil {
		config = approved.Snapshot.Config
	} else {
		snapshot, err := project.Load(root)
		if err != nil {
			return configFailure(err)
		}
		config = snapshot.Config
	}

	if m.Mode == "delegate" {
		host, err := project.ResolveHostPolicy(config)
		if err != nil {
			return configFailure(err)
		}
		if !host.Enabled {
			return failure(2, "C01", "agent.host.worker", "Delegation requires an agent.host.worker mapping in the approved configuration.")
		}
		m.Audit = string(host.AuditDelivery)
		if host.AuditDelivery == project.AuditToolFree {
			m.Audit = "strict"
		}
	} else {
		m.Audit = "command"
		audit, _ := config["audit"].(map[string]any)
		if audit["enabled"] == false {
			m.Audit = "disabled"
		}
	}
	return output(fmt.Sprintf("Mode: %s\nSource: %s\nAudit: %s\n", m.Mode, m.Source, m.Audit), m)
}
