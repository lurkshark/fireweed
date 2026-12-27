package evals_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func Test_PRJ_096_ResolveBuildPolicy(t *testing.T) {
	for _, config := range []map[string]any{nil, {"build": map[string]any{}}} {
		got, err := project.ResolveBuildPolicy(config)
		if err != nil || len(got.Tools) != 0 || len(got.Env) != 0 || got.Cache != nil {
			t.Errorf("ResolveBuildPolicy(%#v) = %#v, %v; want no tools, environment changes or cache", config, got, err)
		}
	}
	config := map[string]any{"build": map[string]any{"tools": []any{"go"}}}
	got, err := project.ResolveBuildPolicy(config)
	if err != nil || !slices.Equal(got.Tools, []string{"go"}) || len(got.Env) != 0 || got.Cache != nil {
		t.Errorf("build policy with tools only = %#v, %v; want go and no environment changes or cache", got, err)
	}

	for _, tc := range []struct {
		name, yaml string
		minFree    uint64
	}{
		{"block", `
build:
  tools: [go, gofmt]
  env:
    GOPROXY: "off"
    BUILD_LABEL: ""
    GOFLAGS: null
  cache:
    key: go-build
    variable: GOCACHE
    min_free_bytes: 16777216
`, 16777216},
		{"flow", `
build: {cache: {variable: GOCACHE, key: go-build}, env: {GOFLAGS: null, BUILD_LABEL: "", GOPROXY: "off"}, tools: [go, gofmt]}
`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			put(t, root, "fireweed.yaml", fixtureConfig+tc.yaml)
			snapshot, err := project.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			got, err := project.ResolveBuildPolicy(snapshot.Config)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Tools, []string{"go", "gofmt"}) {
				t.Errorf("tools = %q; want go and gofmt", got.Tools)
			}
			proxy, label := "off", ""
			wantEnv := map[string]*string{"GOPROXY": &proxy, "BUILD_LABEL": &label, "GOFLAGS": nil}
			if !reflect.DeepEqual(got.Env, wantEnv) {
				t.Errorf("environment = %#v; want GOPROXY=off, an empty BUILD_LABEL and removal of GOFLAGS", got.Env)
			}
			wantCache := project.BuildCachePolicy{Key: "go-build", Variable: "GOCACHE", MinFreeBytes: tc.minFree}
			if got.Cache == nil || *got.Cache != wantCache {
				t.Errorf("cache = %+v; want %+v", got.Cache, wantCache)
			}
		})
	}
}

func Test_PRJ_096_RejectMalformedBuildPolicyWithoutEchoingValues(t *testing.T) {
	const privateValue = "private-build-setting-42"
	for _, tc := range []struct {
		name, setting, field string
		value                any
	}{
		{"build_scalar", "build", "", privateValue},
		{"build_null", "build", "", nil},
		{"tools_scalar", "build.tools", "tools", privateValue},
		{"tool_nonstring", "build.tools", "tools", []any{"go", map[string]any{"input": privateValue}}},
		{"tool_path", "build.tools", "tools", []any{"bin/" + privateValue}},
		{"env_sequence", "build.env", "env", []any{privateValue}},
		{"env_nonstring", "build.env", "env", map[string]any{"GOFLAGS": []any{privateValue}}},
		{"env_invalid_name", "build.env", "env", map[string]any{"BAD=NAME": privateValue}},
		{"env_reserved", "build.env", "env", map[string]any{"FIREWEED_BIN": privateValue}},
		{"cache_sequence", "build.cache", "cache", []any{map[string]any{"key": privateValue}}},
		{"cache_missing_key", "build.cache.key", "cache", map[string]any{"variable": "GOCACHE"}},
		{"cache_missing_variable", "build.cache.variable", "cache", map[string]any{"key": "go-build"}},
		{"cache_parent_key", "build.cache.key", "cache", map[string]any{"key": "..", "variable": "GOCACHE"}},
		{"cache_path_key", "build.cache.key", "cache", map[string]any{"key": "../" + privateValue, "variable": "GOCACHE"}},
		{"cache_invalid_variable", "build.cache.variable", "cache", map[string]any{"key": "go-build", "variable": privateValue + "=bad"}},
		{"cache_reserved_variable", "build.cache.variable", "cache", map[string]any{"key": "go-build", "variable": "FIREWEED_BIN"}},
		{"cache_negative_floor", "build.cache.min_free_bytes", "cache", map[string]any{"key": "go-build", "variable": "GOCACHE", "min_free_bytes": -1}},
		{"cache_noninteger_floor", "build.cache.min_free_bytes", "cache", map[string]any{"key": "go-build", "variable": "GOCACHE", "min_free_bytes": privateValue}},
	} {
		build := tc.value
		if tc.field != "" {
			build = map[string]any{tc.field: tc.value}
		}
		_, err := project.ResolveBuildPolicy(map[string]any{"build": build})
		checkBuildPolicyError(t, tc.name, err, privateValue, tc.setting)
	}

	for _, tc := range []struct {
		name  string
		value any
	}{{"cache_override", privateValue}, {"cache_removal", nil}} {
		_, err := project.ResolveBuildPolicy(map[string]any{"build": map[string]any{
			"cache": map[string]any{"key": "go-build", "variable": "GOCACHE", "min_free_bytes": 0},
			"env":   map[string]any{"GOCACHE": tc.value},
		}})
		checkBuildPolicyError(t, tc.name, err, privateValue, "build.env", "build.cache.variable")
	}
}

func checkBuildPolicyError(t *testing.T, scenario string, err error, privateValue string, settings ...string) {
	t.Helper()
	code, subject, ok := contracts.ErrorCode(err)
	if !ok || code != "C01" {
		t.Errorf("%s: ResolveBuildPolicy error = %v; want C01 identifying %v", scenario, err, settings)
		return
	}
	diagnostic := subject + " " + err.Error()
	if !slices.ContainsFunc(settings, func(setting string) bool { return strings.Contains(diagnostic, setting) }) {
		t.Errorf("%s: diagnostic %q must name one of %v", scenario, diagnostic, settings)
	}
	if strings.Contains(diagnostic, privateValue) {
		t.Errorf("%s: diagnostic exposed the setting's value", scenario)
	}
}
