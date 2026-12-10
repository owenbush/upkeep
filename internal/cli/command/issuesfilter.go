package command

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/patches"
)

// The flags that narrow `issues` once the queue has been read.
//
// --status is the odd one out: it narrows the *scan*, so drupal.org is asked
// for less. Everything here filters what came back, because neither queue's
// listing can be asked for a title, a branch, a category or a priority in a
// way both readers share — and filtering ninety issues locally costs nothing
// next to the request that fetched them.
const (
	flagSearch   = "search"
	flagBranch   = "branch"
	flagCategory = "category"
	flagPriority = "priority"
)

// issueCategories is the --category vocabulary: the word you type, and the
// category drupal.org names it. The words are the ones a migrated project's
// `category::` labels use, so the flag reads the same on both queues.
var issueCategories = map[string]string{
	"bug":     "Bug report",
	"task":    "Task",
	"feature": "Feature request",
	"support": "Support request",
	"plan":    "Plan",
}

// issuePriorities is the --priority vocabulary, drupal.org's own words for its
// priority taxonomy ids.
var issuePriorities = map[string]int{
	"critical": 400,
	"major":    300,
	"normal":   200,
	"minor":    100,
}

// issueFilter is what a run asked to keep. A zero value keeps everything.
type issueFilter struct {
	// words must all appear in the title, case-insensitively, in any order:
	// "alias long" finds "Alias generation breaks on long titles", which an
	// exact substring would not.
	words []string
	// branch is the release line asked for, without drupal.org's -dev suffix.
	branch     string
	categories map[string]bool
	priorities map[int]bool
}

// addIssueFilterFlags declares the post-scan filters.
func addIssueFilterFlags(cmd *cobra.Command) {
	cmd.Flags().String(flagSearch, "",
		"Only issues whose title contains every one of these words (case-insensitive)")
	cmd.Flags().String(flagBranch, "",
		"Only issues filed against this release line, e.g. 2.0.x or 8.x-1.x")
	cmd.Flags().StringSlice(flagCategory, nil,
		"Only these categories: "+strings.Join(sortedKeys(issueCategories), ", ")+" (comma-separated or repeated)")
	cmd.Flags().StringSlice(flagPriority, nil,
		"Only these priorities: critical, major, normal, minor (comma-separated or repeated)")

	completeFrom(cmd, flagCategory, sortedKeys(issueCategories))
	completeFrom(cmd, flagPriority, []string{"critical", "major", "normal", "minor"})
}

// parseIssueFilter reads the filters, refusing a value it does not know.
//
// Refused rather than ignored: a filter that silently matched nothing would
// print an empty table, which reads as "this module has no such issues", and
// one silently dropped would print the whole queue as though it had been
// narrowed. Either is a wrong answer delivered confidently.
func parseIssueFilter(cmd *cobra.Command) (issueFilter, error) {
	filter := issueFilter{
		words:  strings.Fields(strings.ToLower(cli.Flag(cmd, flagSearch))),
		branch: strings.TrimSuffix(strings.TrimSpace(cli.Flag(cmd, flagBranch)), "-dev"),
	}

	categories, err := pickNamed(cmd, flagCategory, issueCategories)
	if err != nil {
		return issueFilter{}, err
	}
	filter.categories = categories

	priorities, err := pickNamed(cmd, flagPriority, issuePriorities)
	if err != nil {
		return issueFilter{}, err
	}
	filter.priorities = priorities

	return filter, nil
}

// keeps is whether an issue passes every filter that was given.
func (f issueFilter) keeps(issue drupal.Issue) bool {
	title := strings.ToLower(issue.Title)
	for _, word := range f.words {
		if !strings.Contains(title, word) {
			return false
		}
	}

	if f.branch != "" && !onBranch(issue, f.branch) {
		return false
	}
	if len(f.categories) > 0 && !f.categories[issue.Category] {
		return false
	}
	if len(f.priorities) > 0 && !f.priorities[issue.Priority] {
		return false
	}

	return true
}

// apply narrows the contributions, and counts the issues --branch could not
// place because they name no version at all.
//
// Those are counted rather than quietly dropped: an issue with an empty
// version field is not on some other branch, it is on no stated branch, and a
// maintainer filtering by line may well want to know there are some.
func (f issueFilter) apply(contributions []patches.Contribution) ([]patches.Contribution, int) {
	kept := make([]patches.Contribution, 0, len(contributions))
	unversioned := 0
	for _, contribution := range contributions {
		if f.keeps(contribution.Issue) {
			kept = append(kept, contribution)

			continue
		}
		if f.branch != "" && strings.TrimSpace(contribution.Issue.Version) == "" {
			unversioned++
		}
	}

	return kept, unversioned
}

// onBranch is whether an issue's version field means that release line.
//
// The field holds whatever anyone typed — "2.0.x-dev", "2.0.0", "2.0.5" — so
// it is matched through drupal.BranchCandidates, the same reading the patch
// surface uses to pick a base branch: every one of those is on 2.0.x.
func onBranch(issue drupal.Issue, branch string) bool {
	for _, candidate := range drupal.BranchCandidates(issue.Version) {
		if candidate == branch {
			return true
		}
	}

	return false
}

// selectedStatuses is which open statuses the scan covers.
//
// Several may be named, comma-separated or by repeating the flag, so "what is
// waiting on me" is one run: --status=review,rtbc. An unrecognised value is
// refused and the valid ones listed. It used to fall back to every open status,
// on the reasoning that an empty table would read as "no such issues" — but
// the fall back was worse in the same way: `--status=needswork` printed the
// whole queue under a command line that said it had been narrowed.
func selectedStatuses(cmd *cobra.Command) ([]drupal.IssueStatus, error) {
	requested, _ := cmd.Flags().GetStringSlice("status")
	if len(requested) == 0 {
		return drupal.OpenStatuses(), nil
	}

	// Every status wearing a requested label, not the first: two of
	// drupal.org's statuses are both called "postponed" — plain, and "needs
	// more info" — and a scan that took one of them would quietly omit half
	// the postponed queue.
	matched := make([]drupal.IssueStatus, 0, len(requested)+1)
	for _, word := range requested {
		word = strings.ToLower(strings.TrimSpace(word))
		found := false
		for _, status := range drupal.OpenStatuses() {
			if strings.ToLower(statusFlagName(status)) == word {
				found = true
				if !containsStatus(matched, status) {
					matched = append(matched, status)
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown --status %q: use one of %s",
				word, strings.Join(statusFlagNames(), ", "))
		}
	}

	return matched, nil
}

// statusFlagNames is every --status value, once each, in drupal.org's order.
func statusFlagNames() []string {
	seen := map[string]bool{}
	names := make([]string, 0, len(drupal.OpenStatuses()))
	for _, status := range drupal.OpenStatuses() {
		if name := statusFlagName(status); !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	return names
}

func containsStatus(statuses []drupal.IssueStatus, want drupal.IssueStatus) bool {
	for _, status := range statuses {
		if status == want {
			return true
		}
	}

	return false
}

// pickNamed turns a list flag's words into the values they name, refusing
// any word the vocabulary does not have.
func pickNamed[V comparable](cmd *cobra.Command, flag string, vocabulary map[string]V) (map[V]bool, error) {
	words, _ := cmd.Flags().GetStringSlice(flag)
	if len(words) == 0 {
		return nil, nil
	}

	picked := make(map[V]bool, len(words))
	for _, word := range words {
		value, known := vocabulary[strings.ToLower(strings.TrimSpace(word))]
		if !known {
			return nil, fmt.Errorf("unknown --%s %q: use one of %s",
				flag, word, strings.Join(sortedKeys(vocabulary), ", "))
		}
		picked[value] = true
	}

	return picked, nil
}

// completeFrom offers a fixed list of words for a flag.
func completeFrom(cmd *cobra.Command, flag string, words []string) {
	_ = cmd.RegisterFlagCompletionFunc(flag,
		func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return words, cobra.ShellCompDirectiveNoFileComp
		})
}

func sortedKeys[V any](vocabulary map[string]V) []string {
	keys := make([]string, 0, len(vocabulary))
	for key := range vocabulary {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}
