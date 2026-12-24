package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
)

type doctorAgentProbe struct {
	request    gitstore.Request
	promptFile string
}

func (p doctorAgentProbe) cleanup() {
	if p.promptFile != "" {
		_ = os.Remove(p.promptFile)
	}
}

func (d *doctorState) prepareAgentProbe(profile project.AgentProfile, wrap any, common, prompt string) (doctorAgentProbe, error) {
	probe := doctorAgentProbe{request: gitstore.Request{Dir: d.root, Timeout: d.req.Timeout}}
	if probe.request.Timeout <= 0 {
		probe.request.Timeout = 3 * time.Minute
	}
	if profile.Transport == project.PromptStdin {
		probe.request.Input = []byte(prompt)
	}
	if profile.Transport == project.PromptFile || profile.Transport == project.PromptBoth {
		path, err := writeDoctorPromptFile(prompt)
		if err != nil {
			return doctorAgentProbe{}, err
		}
		probe.promptFile = path
	}

	values := map[string]string{"prompt": prompt, "prompt_file": probe.promptFile, "git_common_dir": common}
	args, err := agentArgs(profile.Command, values)
	if err == nil && wrap != nil {
		var prefix []string
		prefix, err = agentArgs(wrap, values)
		if err != nil {
			err = fmt.Errorf("agent.wrap: %w", err)
		}
		args = append(prefix, args...)
	}
	if err != nil {
		probe.cleanup()
		return doctorAgentProbe{}, err
	}
	probe.request.Args = args
	return probe, nil
}

func writeDoctorPromptFile(prompt string) (string, error) {
	file, err := os.CreateTemp("", "fireweed-doctor-prompt-")
	if err != nil {
		return "", err
	}
	path, pathErr := filepath.Abs(file.Name())
	_, writeErr := file.WriteString(prompt)
	if err := errors.Join(pathErr, writeErr, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return path, nil
}

const doctorTransportBytes = 2 << 20
const doctorTransportPattern = "λЖϟӜ"

// The receiver takes the expanded wrapper and command as opaque arguments so
// the OS applies its exec limits without running project code. A file route
// must carry the path in those arguments, either literally or shell-quoted.
const doctorTransportReceiver = `
transport=$1
file=$2
quoted_file=$3
shift 3
if [ "$transport" = stdin ]; then
    exec /bin/cat
fi
if [ -n "$file" ]; then
    found=
    for arg in "$@"; do
        case "$arg" in
            *"$file"*|*"$quoted_file"*) found=yes; break ;;
        esac
    done
    [ "$found" = yes ] || exit 1
    /bin/cat < "$file" || exit 1
fi
case "$transport" in
    inline|both) printf '%s\000' "$@" >&2 ;;
esac
`

func (d *doctorState) probePromptTransport(profile project.AgentProfile, wrap any, common string) (string, error) {
	transport := profile.Transport
	if transport == project.PromptNone {
		return "", nil
	}
	prompt := strings.Repeat(doctorTransportPattern, doctorTransportBytes/len(doctorTransportPattern))
	probe, err := d.prepareAgentProbe(profile, wrap, common, prompt)
	if err != nil {
		return "", errors.New("could not prepare prompt delivery")
	}
	defer probe.cleanup()
	request := probe.request
	request.Args = append([]string{"/bin/sh", "-c", doctorTransportReceiver, "doctor-receiver",
		string(transport), probe.promptFile, shellQuote(probe.promptFile)}, request.Args...)
	result, err := gitstore.Run(d.ctx, request)
	if err != nil {
		// Process errors and output can include expanded arguments. Report only
		// known causes from the local receiver.
		switch {
		case errors.Is(err, syscall.E2BIG):
			return "", syscall.E2BIG
		case errors.Is(err, context.Canceled):
			return "", context.Canceled
		case errors.Is(err, context.DeadlineExceeded):
			return "", context.DeadlineExceeded
		default:
			return "", errors.New("local receiver could not read the prompt")
		}
	}

	if transport == project.PromptInline || transport == project.PromptBoth {
		// NUL separates arguments, so a match must arrive in a single argument.
		offset := strings.Index(result.Stderr, prompt)
		if offset < 0 {
			return "", errors.New("local receiver did not receive the complete inline prompt")
		}
		if transport == project.PromptInline {
			received := result.Stderr[offset : offset+len(prompt)]
			return fmt.Sprintf("%x", sha256.Sum256([]byte(received))), nil
		}
	}
	if result.Stdout != prompt {
		return "", errors.New("local receiver read different prompt bytes")
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(result.Stdout))), nil
}

func (d *doctorState) reportPromptTransport(role string, transport project.PromptTransport, digest string, err error, shortOversized bool) {
	name := role + " transport"
	if transport == project.PromptNone {
		d.check(name, "", false, "none, 0 bytes, untested (no prompt route)")
		return
	}
	detail := fmt.Sprintf("%s, %d bytes", transport, doctorTransportBytes)
	if err == nil {
		d.check(name, "", true, detail+", passed, SHA-256 "+digest)
		return
	}

	inline := transport == project.PromptInline || transport == project.PromptBoth
	oversized := errors.Is(err, syscall.E2BIG)
	remedy := "Check agent.stdin and ensure the command and wrapper read the prompt from stdin."
	switch {
	case inline:
		remedy = "Replace {prompt} with file or stdin delivery."
	case oversized:
		remedy = "Reduce the size of command arguments or environment variables."
	case transport == project.PromptFile:
		remedy = "Set TMPDIR to an existing writable directory and check {prompt_file} in the command and wrapper."
	}
	detail += ", failed: " + err.Error() + ". " + remedy
	d.check(name, "", false, detail)
	d.issue("C15", name+" "+detail, "", inline && oversized && !shortOversized)
}
