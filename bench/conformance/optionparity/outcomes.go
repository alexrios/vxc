package optionparity

import (
	"fmt"
	"strings"

	"golang.org/x/tools/txtar"
)

const (
	outcomeMarker = "outcome: default issue limits from @recorded\n"
	maxSameIssues = 3
	maxPerLinter  = 50
)

type issueCandidate struct {
	line, text, block string
}

func issueSummary(linter string, n int) string {
	return fmt.Sprintf("%d issues:\n* %s: %d\n", n, linter, n)
}

func defaultCandidates(files []txtar.File, linter string) ([]issueCandidate, error) {
	recorded, found, err := decode(RecordedFile, files)
	if err != nil || !found || recorded.Exit != 1 {
		return nil, fmt.Errorf("expected findings in %s", RecordedFile)
	}
	var issues []issueCandidate
	rest := recorded.Stdout
	for line := range strings.SplitAfterSeq(recorded.Stdout, "\n") {
		if summaryLine.MatchString(strings.TrimSuffix(line, "\n")) {
			break
		}
		if m := lineHead.FindStringSubmatch(line); m != nil {
			text, ok := strings.CutSuffix(line[len(m[0]):], " ("+linter+")\n")
			if !ok {
				return nil, fmt.Errorf("expected only %s findings in %s", linter, RecordedFile)
			}
			issues = append(issues, issueCandidate{line: m[1], text: text})
		}
		if len(issues) == 0 {
			return nil, fmt.Errorf("unrecognized issue in %s", RecordedFile)
		}
		issues[len(issues)-1].block += line
		rest = rest[len(line):]
	}
	if len(issues) == 0 || rest != issueSummary(linter, len(issues)) {
		return nil, fmt.Errorf("invalid issue summary in %s", RecordedFile)
	}
	return issues, nil
}

func defaultOutcome(issues []issueCandidate, linter, stdout string) (string, error) {
	covered := map[string]bool{}
	count := map[string]int{}
	for _, issue := range issues {
		rest, ok := strings.CutPrefix(stdout, issue.block)
		if !ok {
			continue
		}
		if covered[issue.line] {
			return "", fmt.Errorf("multiple issues on %s", issue.line)
		}
		covered[issue.line] = true
		count[issue.text]++
		if count[issue.text] > maxSameIssues {
			return "", fmt.Errorf("more than %d issues with text %q", maxSameIssues, issue.text)
		}
		stdout = rest
	}
	total := len(covered)
	if total > maxPerLinter || stdout != issueSummary(linter, total) {
		return "", fmt.Errorf("expected an ordered subset of %s with a matching summary and at most %d issues", RecordedFile, maxPerLinter)
	}
	if total < maxPerLinter {
		for _, issue := range issues {
			if count[issue.text] == maxSameIssues {
				covered[issue.line] = true
			}
		}
		for _, issue := range issues {
			if !covered[issue.line] {
				return "", fmt.Errorf("no issue kept on %s and no applicable limit", issue.line)
			}
		}
	}
	return outcomeMarker + stdout, nil
}
