// Package review compares a saved Python working tree with its last commit.
package review

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Location struct {
	File string
	Line int
}
type Issue struct {
	Location
	Kind, Message string
}
type Change struct {
	File, Status   string
	Added, Removed int
	Patch          string
	Issues         []Issue
	lines          map[int]bool
}
type Reference struct {
	Location
	Test bool
	Note string
}
type Impact struct {
	Location
	Name, Status, Before, After string
	References                  []Reference
}
type Report struct {
	Changes  []*Change
	Impacts  []*Impact
	Warnings []string
	Indexed  int
}

func git(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "--literal-pathspecs", "-c", "core.fsmonitor=false"}, args...)...)
	return cmd.Output()
}

func paths(raw []byte) []string {
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
}

var hunk = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,[0-9]+)? @@`)

// Git supplies one-based new-side line numbers. Removed lines have no editor location.
func (c *Change) readPatch(raw string) {
	c.lines = map[int]bool{}
	var patch strings.Builder
	line := 0
	started := false
	for _, s := range strings.Split(raw, "\n") {
		if m := hunk.FindStringSubmatch(s); m != nil {
			started = true
			line, _ = strconv.Atoi(m[1])
			fmt.Fprintf(&patch, "@@ line %d @@\n", line)
		} else if started && strings.HasPrefix(s, "+") {
			c.Added++
			c.lines[line] = true
			fmt.Fprintf(&patch, "+%d %s\n", line, s[1:])
			line++
		} else if started && strings.HasPrefix(s, "-") {
			c.Removed++
			patch.WriteString(s + "\n")
		}
	}
	if patch.Len() <= 24000 {
		c.Patch = patch.String()
	}
}

func addedPatch(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	return "@@ -0,0 +1 @@\n+" + strings.ReplaceAll(strings.TrimSuffix(string(src), "\n"), "\n", "\n+")
}

func Run(ctx context.Context) (Report, error) {
	var report Report
	listed, err := git(ctx, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return report, fmt.Errorf("open a Git repository and check that Git is installed")
	}
	changed := map[string]bool{}
	_, headErr := git(ctx, "rev-parse", "--verify", "HEAD")
	if headErr == nil {
		raw, err := git(ctx, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", "HEAD", "--", ".")
		if err != nil {
			return report, fmt.Errorf("Git could not compare saved files with HEAD")
		}
		for _, p := range paths(raw) {
			changed[p] = true
		}
	}
	others, err := git(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return report, err
	}
	untracked := map[string]bool{}
	for _, p := range paths(others) {
		untracked[p] = true
		changed[p] = true
	}
	files := map[string]bool{}
	for _, p := range paths(listed) {
		files[p] = true
		if headErr != nil {
			changed[p] = true
			untracked[p] = true
		}
	}
	for p := range changed {
		files[p] = true
	}
	var names []string
	for p := range files {
		if strings.HasSuffix(p, ".py") && filepath.IsLocal(p) {
			names = append(names, p)
		}
	}
	sort.Strings(names)
	root, err := os.OpenRoot(".")
	if err != nil {
		return report, err
	}
	defer root.Close()
	idx := newIndex()
	for _, p := range names {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		src, err := readSource(root, p)
		deleted := os.IsNotExist(err) && changed[p] && !untracked[p]
		if err != nil && !deleted {
			report.Warnings = append(report.Warnings, p+": unreadable, linked or larger than 1 MiB")
			continue
		}
		var c *Change
		if changed[p] {
			c = &Change{File: p, Status: "Modified"}
			if untracked[p] {
				c.Status = "Added"
				c.readPatch(addedPatch(src))
			} else {
				diff, err := git(ctx, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--unified=0", "HEAD", "--", p)
				if err != nil {
					return report, fmt.Errorf("cannot read changes for %s", p)
				}
				c.readPatch(string(diff))
				old, err := git(ctx, "cat-file", "blob", "HEAD:"+p)
				if err != nil {
					if deleted {
						return report, fmt.Errorf("could not read deleted file %s", p)
					}
					c.Status = "Added"
				} else if len(old) <= 1<<20 {
					idx.parse(p, old, nil, true, &report)
				} else {
					report.Warnings = append(report.Warnings, p+": previous version exceeds 1 MiB")
				}
				if deleted {
					c.Status = "Deleted"
				}
			}
			report.Changes = append(report.Changes, c)
		}
		if !deleted {
			idx.parse(p, src, c, false, &report)
			report.Indexed++
		}
	}
	idx.finish(&report)
	for _, c := range report.Changes {
		sort.SliceStable(c.Issues, func(i, j int) bool { return c.Issues[i].Line < c.Issues[j].Line })
	}
	return report, nil
}

func readSource(root *os.Root, p string) ([]byte, error) {
	info, err := root.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("unsupported file")
	}
	f, err := root.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if len(src) > 1<<20 || bytes.IndexByte(src, 0) >= 0 {
		return nil, fmt.Errorf("unsupported content")
	}
	return src, err
}
