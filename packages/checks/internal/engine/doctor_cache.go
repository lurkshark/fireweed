package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/project"
)

const (
	doctorCacheTools      = "build cache tools"
	doctorCacheSpace      = "build cache free bytes"
	doctorCacheController = "build cache controller access"
	doctorCacheSandbox    = "build cache worker sandbox access"
)

func (d *doctorState) preflightCache(root string) (release func() error, ok bool) {
	cache := d.buildPolicy.Cache
	if cache == nil {
		return nil, true
	}
	var missing []string
	for _, tool := range d.buildPolicy.Tools {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if len(missing) != 0 {
		d.failCacheCheck(doctorCacheTools, "Unavailable tools: "+strings.Join(missing, ", ")+". Install them or add their executable directories to PATH.")
		d.check(doctorCacheSpace, "", false, "untested after tool check failed")
		d.check(doctorCacheController, "", false, "untested after tool check failed")
		return nil, false
	}
	d.check(doctorCacheTools, "", true, "all configured tools are available on PATH")

	// Acquisition checks the floor and creates a temporary file in the cache
	// before returning a lease. Keep the cache protected through the probes.
	env, release, err := project.AcquireBuildCache(root, *cache)
	if err != nil {
		d.reportCacheAcquisitionFailure(err, cache.MinFreeBytes)
		return nil, false
	}
	d.cachePath = env[cache.Variable]
	d.cacheSpacePassed(cache.MinFreeBytes)
	d.check(doctorCacheController, "", true, "controller created and removed a temporary file in the cache")
	return release, true
}

func (d *doctorState) cacheSpacePassed(floor uint64) {
	d.check(doctorCacheSpace, "", true, fmt.Sprintf("available space meets the %d-byte floor", floor))
}

func (d *doctorState) reportCacheAcquisitionFailure(err error, floor uint64) {
	// Acquisition uses one error code for space, ownership and write failures.
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		message := cause.Error()
		switch {
		case strings.HasPrefix(message, "available cache space is below"):
			d.failCacheCheck(doctorCacheSpace, message)
		case strings.HasPrefix(message, "check available cache space"), message == "cannot determine available cache space":
			d.failCacheCheck(doctorCacheSpace, message+". Check that the cache filesystem is mounted and reports available space.")
		case strings.HasPrefix(message, "cache directory is not writable"):
			d.cacheSpacePassed(floor)
			d.failCacheCheck(doctorCacheController, message+". Check cache directory permissions and ownership to restore controller write access.")
			return
		default:
			continue
		}
		d.check(doctorCacheController, "", false, "untested after free space check failed")
		return
	}
	d.check(doctorCacheSpace, "", false, "unconfirmed after cache acquisition failed")
	d.failCacheCheck(doctorCacheController, err.Error()+". Check cache directory permissions and ownership to restore controller write access.")
}

func (d *doctorState) failCacheCheck(name, detail string) {
	detail = d.redactBuildValues(detail)
	d.check(name, "", false, detail)
	d.issue("C14", name+": "+detail, "", false)
}

func (d *doctorState) workerCacheChallenge(run string) (markerPath, instruction string) {
	marker := ".fireweed-doctor-" + run
	variable := d.buildPolicy.Cache.Variable
	return filepath.Join(d.cachePath, marker), fmt.Sprintf("\nBefore replying, write a marker file at $%s/%s using the %s environment variable.", variable, marker, variable)
}

func (d *doctorState) checkWorkerCache(marker string, transport project.PromptTransport) string {
	if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
		d.cacheSandbox.Passed = true
		d.cacheSandbox.Detail = "worker created the requested file in the cache through the configured sandbox"
		return ""
	}
	detail := "Worker sandbox cache write unconfirmed. Configure the worker sandbox to allow writes to the managed cache directory and check agent.wrap."
	if transport == project.PromptNone {
		detail = "Worker sandbox cache write untested. Configure a worker prompt route to request the cache write."
	}
	d.cacheSandbox.Detail = detail
	return detail
}

func buildValueRedactor(env map[string]*string) *strings.Replacer {
	var values []string
	for _, value := range env {
		if value != nil && *value != "" {
			values = append(values, *value)
		}
	}
	if len(values) == 0 {
		return nil
	}
	// Prefer the full value over shorter overlapping values and preserve
	// line counts when taking the output tail after redaction.
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, value := range values {
		pairs = append(pairs, value, "[redacted]"+strings.Repeat("\n", strings.Count(value, "\n")))
	}
	return strings.NewReplacer(pairs...)
}

func (d *doctorState) redactBuildValues(text string) string {
	if d.buildRedactor == nil {
		return text
	}
	return d.buildRedactor.Replace(text)
}
