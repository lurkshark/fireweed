package entry

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
	"gopkg.in/yaml.v3"
)

type caseCounts struct {
	Passed   int `json:"passed"`
	Skipped  int `json:"skipped"`
	Deferred int `json:"deferred"`
}

func (c caseCounts) text() string {
	return fmt.Sprintf("%d executed passes, %d ordinary skips, %d deferred.", c.Passed, c.Skipped, c.Deferred)
}

type coverageReport struct {
	checks.Report
	ConditionalCases []checks.ConditionalCaseResult `json:"conditional_cases"`
	Counts           caseCounts                     `json:"case_counts"`
}

func evaluate(snapshot project.Snapshot, module, bin string, timeout time.Duration, items []contracts.Item, declarations []project.ConditionalCase) (coverageReport, error) {
	var result coverageReport
	report, err := checks.Evaluate(background(), checks.HookRequest{Snapshot: snapshot, Module: module, Bin: bin, Timeout: timeout})
	result.Report = report
	if err != nil {
		return result, evalConditionalError(err, declarations, "")
	}
	result.ConditionalCases, err = checks.RequireConditionalCases(report, declarations)
	if err != nil {
		if code, id, _ := contracts.ErrorCode(err); code == "E01" {
			for _, testcase := range result.ConditionalCases {
				if testcase.Declaration.Due && testcase.Declaration.ID == id && testcase.Case.Result == "fail" {
					if testcase.Case.Failure != "" {
						err = fmt.Errorf("%w. JUnit failure %q", err, testcase.Case.Failure)
					}
					break
				}
			}
		}
		return result, err
	}
	if err = checks.RequireCoverage(report, items); err == nil {
		err = checks.RequirePass(report, items)
	}
	if err != nil {
		_, id, _ := contracts.ErrorCode(err)
		return result, evalConditionalError(err, declarations, id)
	}
	for _, testcase := range report.Cases {
		switch testcase.Result {
		case "pass":
			result.Counts.Passed++
		case "skip":
			result.Counts.Skipped++
		}
	}
	for _, testcase := range result.ConditionalCases {
		if testcase.Deferred {
			result.Counts.Deferred++
			result.Counts.Skipped--
		}
	}
	return result, nil
}

func evalConditionalError(err error, declarations []project.ConditionalCase, id string) error {
	for _, declaration := range declarations {
		if id == "" || declaration.ID == id {
			err = fmt.Errorf("%w. %s", err, conditionalCaseText(declaration))
		}
	}
	return err
}

func conditionalCaseText(declaration project.ConditionalCase) string {
	return fmt.Sprintf("%s testcase %q / %q for %s declared by %q, requires %q. Reason %q",
		declaration.Module, declaration.Classname, declaration.Name, declaration.ID,
		declaration.Change, declaration.Requires, declaration.Reason)
}

func writeDeferred(plain *strings.Builder, cases []checks.ConditionalCaseResult) {
	for _, testcase := range cases {
		if testcase.Deferred {
			fmt.Fprintf(plain, "Deferred %s\n", conditionalCaseText(testcase.Declaration))
		}
	}
}

func coverageConditionalCases(root, selector string, approved *workflow.ApprovedSnapshot) ([]project.ConditionalCase, error) {
	if approved != nil {
		switch selector {
		case "", approved.Slug, approved.Path, path.Base(approved.Path):
			// Current provides the claim's phase base even when the live change
			// document cannot be parsed. Only the held base is used here.
			state, err := workflow.Current(root, "")
			if state.PhaseBase == "" {
				return nil, err
			}
			if selector == "" {
				return committedConditionalCases(root, state.PhaseBase, "", nil)
			}
			return committedConditionalCases(root, state.PhaseBase, approved.Path, approved)
		}
	}
	return discoverConditionalCases(root, selector)
}

// Give the project registry a view of the recorded inputs. The temporary
// index and checkout keep committed declarations independent of working edits
// and require neither local reports nor Fireweed refs.
func committedConditionalCases(root, revision, through string, approved *workflow.ApprovedSnapshot) ([]project.ConditionalCase, error) {
	scratch, err := os.MkdirTemp("", "fireweed-conditional-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	metadata := filepath.Join(scratch, "project")
	if err := os.Mkdir(metadata, 0700); err != nil {
		return nil, err
	}
	git := func(input string, args ...string) (string, error) {
		result, err := gitstore.Run(background(), gitstore.Request{
			Args: append([]string{"git", "--no-optional-locks"}, args...), Dir: root,
			Env:   map[string]string{"GIT_INDEX_FILE": filepath.Join(scratch, "index"), "GIT_NO_LAZY_FETCH": "1", "GIT_TERMINAL_PROMPT": "0"},
			Input: []byte(input), Timeout: 2 * time.Minute,
		})
		if err != nil {
			return "", fmt.Errorf("read conditional case metadata at %s: %s: %w", revision, strings.TrimSpace(result.Stderr), err)
		}
		return result.Stdout, nil
	}
	if _, err := git("", "read-tree", revision); err != nil {
		return nil, err
	}
	files, err := git("", "ls-files", "-z", "--", "fireweed.yaml", "changes", ":(glob)**/SPEC.md")
	if err != nil {
		return nil, err
	}
	if _, err := git(files, "checkout-index", "--prefix="+metadata+string(filepath.Separator), "-z", "--stdin"); err != nil {
		return nil, err
	}
	if err := prepareConditionalConfig(root, metadata); err != nil {
		return nil, coded("C01", "fireweed.yaml", err)
	}
	declarations, err := discoverConditionalCases(metadata, through)
	if err != nil || approved == nil {
		return declarations, err
	}
	return assignConditionalIDs(metadata, approved, declarations)
}

// The command has already checked compatibility against its live or held
// configuration. The temporary project uses the recorded module metadata.
func prepareConditionalConfig(root, metadata string) error {
	const name = "fireweed.yaml"
	file := filepath.Join(metadata, name)
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		data, err = os.ReadFile(filepath.Join(root, name))
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var config map[string]any
	if err := decoder.Decode(&config); err != nil {
		return err
	}
	var extra any
	if config == nil || decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("expected one YAML mapping")
	}
	delete(config, "fireweed")
	delete(config, "version")
	data, err = yaml.Marshal(config)
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(file, data, 0600)
}

var conditionalHandle = regexp.MustCompile(`new:[a-z0-9-]+`)
var conditionalChangeFile = regexp.MustCompile(`^[0-9]{4,}-([a-z0-9-]+)\.md$`)

func conditionalChangeSlug(file string) string {
	if match := conditionalChangeFile.FindStringSubmatch(file); match != nil {
		return match[1]
	}
	return ""
}

// Start can hold assigned IDs before committing the change. The approved and
// recorded projections have the same item order, including the assigned items.
func assignConditionalIDs(root string, approved *workflow.ApprovedSnapshot, declarations []project.ConditionalCase) ([]project.ConditionalCase, error) {
	index := slices.IndexFunc(declarations, func(d project.ConditionalCase) bool {
		return d.Change == approved.Slug && conditionalHandle.MatchString(d.ID+" "+d.Classname+" "+d.Name+" "+d.Reason)
	})
	if index < 0 {
		return declarations, nil
	}
	projected, err := project.Project(root, approved.Path)
	if err != nil {
		return nil, err
	}
	target := declarations[index]
	before, _ := moduleByName(projected, target.Module)
	after, _ := moduleByName(approved.Snapshot, target.Module)
	original, err := specItems(before)
	if err != nil {
		return nil, err
	}
	assigned, err := specItems(after)
	if err != nil {
		return nil, err
	}
	if len(original) != len(assigned) {
		return nil, fmt.Errorf("cannot align recorded and approved specs for %s", conditionalCaseText(target))
	}
	replacements := make(map[string]string)
	for i, item := range original {
		if item.ID != assigned[i].ID {
			replacements[item.ID] = assigned[i].ID
		}
	}
	replace := func(text string) string {
		return conditionalHandle.ReplaceAllStringFunc(text, func(token string) string {
			if id, found := replacements[token]; found {
				return id
			}
			return token
		})
	}
	for i, declaration := range declarations {
		if declaration.Change != approved.Slug {
			continue
		}
		declaration.ID = replace(declaration.ID)
		declaration.Classname = replace(declaration.Classname)
		declaration.Name = replace(declaration.Name)
		declaration.Reason = replace(declaration.Reason)
		declarations[i] = declaration
	}
	return declarations, nil
}

func discoverConditionalCases(root, through string) ([]project.ConditionalCase, error) {
	declarations, err := project.ConditionalCases(root, through, false)
	if err != nil {
		code, file, ok := contracts.ErrorCode(err)
		if ok {
			if message := conditionalDiscoveryDetail(root, file, err.Error()); message != err.Error() {
				return nil, coded(code, file, fmt.Errorf("%w%s", err, strings.TrimPrefix(message, err.Error())))
			}
		}
	}
	return declarations, err
}

// Registry validation can identify the affected document without naming the
// requirement. Include the declaration identities from that same document.
func conditionalDiscoveryDetail(root, file, message string) string {
	if !strings.Contains(message, "conditional_cases") || !strings.HasPrefix(file, "changes/") {
		return message
	}
	slug := conditionalChangeSlug(path.Base(file))
	if slug == "" {
		return message
	}
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return message
	}
	doc, err := contracts.ParseDocument(string(body))
	if err != nil {
		return message
	}
	records, _ := doc.Frontmatter["conditional_cases"].([]any)
	for _, raw := range records {
		fields, _ := raw.(map[string]any)
		id, _ := fields["id"].(string)
		prerequisite, _ := fields["requires"].(string)
		if id != "" && prerequisite != "" {
			message += fmt.Sprintf(". %q requires %q for %s", slug, prerequisite, id)
		}
	}
	return message
}
