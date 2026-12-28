package evals_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func Test_AST_101_NextAcpxArgvExample(t *testing.T) {
	for _, example := range helpAgentExamples(mustCommandHelp(t, "next")) {
		args, ok := example.Commands[example.Default].([]any)
		if !ok || len(args) == 0 {
			continue
		}
		executable, ok := args[0].(string)
		if !ok || filepath.Base(executable) != "acpx" {
			continue
		}
		if slices.Contains(example.Stdin, example.Default) {
			t.Error("the acpx file-input alias must be outside agent.stdin")
		}
		argv := make([]string, 0, len(args))
		for _, arg := range args {
			value, ok := arg.(string)
			if !ok {
				t.Fatalf("each acpx argv entry must be a YAML string, got %#v", arg)
			}
			argv = append(argv, value)
		}
		execIndex := slices.Index(argv, "exec")
		if execIndex < 1 {
			t.Fatalf("expected an acpx exec command, got %q", argv)
		}
		global, prompt := argv[1:execIndex], argv[execIndex+1:]
		requireAcpxArg(t, global, "--agent", "", "a local adapter executable")
		requireAcpxArg(t, global, "--model", "", "an explicit model ID")
		requireAcpxArg(t, global, "--auth-policy", "fail", "fail on missing authentication")
		requireAcpxArg(t, global, "--non-interactive-permissions", "fail", "fail when an approval prompt cannot be shown")
		requireAcpxArg(t, global, "--prompt-retries", "0", "zero acpx prompt retries")
		requireAcpxArg(t, global, "--format", "quiet", "quiet output")
		if !slices.Contains(global, "--deny-all") || slices.Contains(global, "--approve-all") || slices.Contains(global, "--approve-reads") {
			t.Errorf("expected a single deny-all permission mode, got %q", global)
		}
		requireAcpxArg(t, prompt, "--config-option", "mode=workspace-write", "adapter workspace-write mode")
		requireAcpxArg(t, prompt, "--config-option", "reasoning_effort=high", "explicit adapter reasoning effort")
		if slices.Contains(prompt, "-f") {
			requireAcpxArg(t, prompt, "-f", "{prompt_file}", "prompt file delivery")
		} else {
			requireAcpxArg(t, prompt, "--file", "{prompt_file}", "prompt file delivery")
		}
		if slices.ContainsFunc(argv, func(arg string) bool { return strings.Contains(arg, "{prompt}") }) {
			t.Error("the acpx argv example must deliver the prompt via its file path")
		}
		return
	}
	t.Error("next help must show a YAML argv example selecting acpx through agent.default and agent.commands")
}

func requireAcpxArg(t *testing.T, argv []string, flag, value, description string) {
	t.Helper()
	for i, arg := range argv {
		if arg != flag || i+1 == len(argv) {
			continue
		}
		candidate := argv[i+1]
		if candidate == value && value != "" || value == "" && candidate != "" && !strings.HasPrefix(candidate, "-") {
			return
		}
	}
	t.Errorf("acpx argv must specify %s with %s, got %q", description, flag, argv)
}

func Test_AST_101_NextAcpxSessionAndRetention(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "next"))
	requireContextHelpPassage(t, passages, "explain that acpx exec starts a new session for each Fireweed attempt",
		`\bacpx\b`, `\bexec\b`, `\b(?:starts?|creates?|opens?|uses?|runs?)\b[^.!?]*\b(?:fresh|new|temporary|one[- ]shot)\b[^.!?]*\bsessions?\b`,
		`\b(?:each|every|per)\b[^.!?]*\b(?:attempt|invocation|run)\b`)
	requireContextHelpPassage(t, passages, "distinguish fresh session history from provider transcript retention",
		`\b(?:fresh|temporary|new)\b[^.!?]*\b(?:session|history|invocation)\b|\bacpx\b[^.!?]*\bexec\b`,
		`\b(?:provider|adapter)\b`, `\btranscripts?\b`,
		`\b(?:may|might|can still)\b[^.!?]*\b(?:retain|keep|store|record|log)\w*\b|`+
			`\b(?:cannot|can't|does not|doesn't|no)\b[^.!?]*\b(?:guarantee|prove|prevent|control|imply)\w*\b[^.!?]*\b(?:discard|delet|retain|retention|kept|stor|transcript)\w*\b`)
}

func Test_AST_102_NextAcpxCommandResults(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "next"))
	requireContextHelpPassage(t, passages, "say how Fireweed receives subprocess exit status and preserves partial stdout and stderr in local logs",
		`\bFireweed\b`, `\b(?:command|child|subprocess|acpx)\b`, `\bexit (?:status|code)\b`,
		`\bstdout\b`, `\bstderr\b`, `\b(?:append|write|retain|save|record|capture|preserv)\w*\b`,
		`\blocal\b[^.!?]*\blogs?\b|\.fireweed/runs\b`, `\b(?:partial|incomplete|so far|already captured|before (?:failure|interruption|timeout))\b`)
	requireContextHelpPassage(t, passages, "tie usage limits to a nonzero exit and configured matching on final output lines",
		`\busage (?:limit|stop)\b`, `\b(?:non[- ]?zero|failed|failing)\b[^.!?]*\b(?:exit|status|command)\b`,
		`\blimit_patterns\b`, `\bmatch\w*\b`, `\b(?:last|final|tail)\b[^.!?]*\b(?:lines?|output)\b`)
	requireContextHelpPassage(t, passages, "identify protocol details such as permission requests and session or capability events as opaque to Fireweed",
		`\b(?:ACP|protocol)\b`, `\bpermissions?\b`, `\b(?:capabilit\w*|session updates?|tool calls?|cancell?ation)\b`,
		`\b(?:opaque|unparsed)\b|\b(?:cannot|does not|doesn't)\b[^.!?]*\b(?:interpret|parse|decode|observe|inspect)\b`)
}

func Test_AST_102_NextAcpxAuditIsolation(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "next"))
	requireContextHelpPassage(t, passages, "explain that ACP client tool flags leave native tool access to the adapter sandbox",
		`--no-fs\b`, `--no-terminal\b`, `\b(?:ACP|client)\b`, `\bsandbox\b`,
		`\bnative\b[^.!?]*\b(?:tools?|operations?|access|commands?)\b`)
	requireContextHelpPassage(t, passages, "configure a separate auditor with independent credentials and confinement of reads",
		`\b(?:auditor|audit\.agent)\b`, `\b(?:separate|independent|distinct|dedicated)\b[^.!?]*\b(?:credentials|login|account|authentication)\b`,
		`\b(?:wrapper|sandbox)\b`, `\b(?:restrict|limit|bound|confin|isolat)\w*\b[^.!?]*\b(?:reads?|read access|files?|inputs?|workspace)\b`)
	requireContextHelpPassage(t, passages, "describe the restricted command audit inputs",
		`\baudit(?:or)?\b`, `\b(?:only|restricted|isolated|limited|confined)\b`, `\bchange\b`, `\bprojected spec\b`,
		`\b(?:target|module)\b[^.!?]*\bevals?\b`, `\baudit playbook\b`)
}

func Test_AST_102_NextAcpxFailureAndProbePitfalls(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "next"))
	requireContextHelpPassage(t, passages, "warn that a denied permission request can fail the invocation after edits finish",
		`\b(?:den(?:y|ied|ial)|reject\w*)\b[^.!?]*\bpermission (?:requests?|prompts?)\b|\bpermission (?:requests?|prompts?)\b[^.!?]*\b(?:denied|denial|reject\w*)\b`,
		`\b(?:fail\w*|nonzero exit|exit (?:code |status )?5)\b`,
		`\b(?:after|even if|despite|although|even when)\b[^.!?]*\b(?:edits?|changes?|writes?)\b[^.!?]*\b(?:complet|finish|made|written)\w*\b|`+
			`\b(?:after|even if|despite|although|even when)\b[^.!?]*\b(?:complet|finish|made|written)\w*\b[^.!?]*\b(?:edits?|changes?|writes?)\b`)
	requireContextHelpPassage(t, passages, "warn that raw JSON can echo the doctor token and pass the reply check without an agent reply",
		`\b(?:JSON|NDJSON)\b`, `\bdoctor\b`, `\bFIREWEED_DOCTOR_OK\b`, `\b(?:echo|includ|contain|repeat)\w*\b[^.!?]*\bprompt\b`,
		`\b(?:pass\w*|false positive)\b`,
		`\b(?:without|no)\b[^.!?]*\b(?:reply|repl(?:y|ies|ied)|response|agent text)\b|\b(?:never|did not|does not|doesn't)\b[^.!?]*\b(?:reply|respond|sent? (?:a |any )?(?:reply|response|text))\b`)
}
