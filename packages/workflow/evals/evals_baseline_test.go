package evals_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func Test_FLOW_183_BaselineMustPassAlongsideFailFirst(t *testing.T) {
	const baseline = "packages/alpha/evals/retained.sh"
	for _, kind := range []string{"spec", "fix"} {
		t.Run(kind, func(t *testing.T) {
			added := ""
			if kind == "spec" {
				added = "### new:third\nAlpha MUST expose a third value.\n"
			}
			root := blockFixture(t, "", "", added, "", "")
			const spec = "packages/alpha/SPEC.md"
			write(t, root, spec, strings.Replace(readFile(t, root, spec), "## Decisions", `### ALP-004 [review]
Alpha MUST record a review judgment.

### ALP-005 [quarantine: intermittent fixture]
Alpha MUST expose a fifth value.

## Decisions`, 1))
			if kind == "fix" {
				editRecoveryChange(t, root, func(doc *contracts.Document) {
					delete(doc.Frontmatter, "bases")
					doc.Frontmatter["fixes"] = []string{"ALP-001"}
					doc.Body = contracts.ReplaceSection(doc.Body, "Modified", "\n\n")
				})
			}
			const hook = ".fireweed/eval.sh"
			script := strings.Replace(readFile(t, root, hook), "[ -f .fireweed/unrelated ]", "! sh "+baseline, 1)
			cases := `<testcase name="ALP-004"><failure/></testcase><testcase name="ALP-005"><failure/></testcase>`
			baselineCase := "ALP-002"
			want := map[string]string{"ALP-001": "fail", "ALP-004": "fail", "ALP-005": "fail"}
			if kind == "spec" {
				// The added item follows the highest ID in the retained spec.
				cases += `<testcase name="ALP-006"><failure/></testcase>`
				want["ALP-006"] = "fail"
			} else {
				// A case can reference both a fixed ID and a baseline ID.
				baselineCase = "ALP-002 ALP-001"
				script = strings.Replace(script, `name="ALP-002"`, `name="`+baselineCase+`"`, 1)
			}
			want[baselineCase] = "fail"
			script = strings.Replace(script, `</testsuite>' "$result" "$other"`, cases+`</testsuite>' "$result" "$other"`, 1)
			write(t, root, hook, script)
			write(t, root, baseline, "exit 1\n")
			commit(t, root, "approve baseline and fail-first fixture")
			held := start(t, root)
			pending := readFile(t, root, pendingCommitChange)
			assertCases := func(result workflow.Result) {
				t.Helper()
				got := make(map[string]string)
				for _, c := range result.Reports["alpha"].Cases {
					got[c.Name] = c.Result
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("alpha testcase outcomes = %v, want %v", got, want)
				}
			}

			failed, err := verify(root, false)
			assertCases(failed)
			assertErrorCode(t, "Verify with a failing enforced baseline", err, "E01")
			assertDoneStillHeld(t, root, held, pending)

			write(t, root, baseline, "exit 0\n")
			want[baselineCase] = "pass"
			result, err := done(root)
			if err != nil || result.State.Phase != "audit" {
				t.Fatalf("Done after correcting only the baseline = phase %q, error %v", result.State.Phase, err)
			}
			assertCases(result)
		})
	}
}
