/*
Copyright The Platform Mesh Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package steps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
)

const (
	// EnvVersionLabel names the kcp version in a results file name when the kcp binary
	// cannot be asked, for example a fork build whose version string says nothing useful.
	EnvVersionLabel = "KCP_VERSION_LABEL"
	// EnvFork is set to true by task test-e2e-fork, whose kcp build carries the change under
	// test, so the rows can state the outcome of that build.
	EnvFork = "KCP_FORK"
	// EnvSource says where the kcp build of a run comes from. Each section of a results page
	// repeats it, so a page can be read without knowing which task wrote it.
	EnvSource = "KCP_SOURCE"
	// DefaultVersionLabel is used when neither the variable nor the binary names a version,
	// so a results page is never filed under a version it did not run on.
	DefaultVersionLabel = "unknown"
	// UnknownSource stands in for EnvSource when a run does not set it.
	UnknownSource = "not stated by the run"

	// BindGroupsResults is the results file stem, completed to results/<stem>-<version>.md.
	BindGroupsResults = "bind-groups"

	resultsDirName      = "results"
	sectionPrefix       = "## "
	shortCommitLength   = 9
	versionProbeTimeout = 10 * time.Second
	moduleMarker        = "go.mod"
)

// ForkBuild reports whether the rows run against a kcp build that carries the change under
// test. Any other run counts as stock kcp.
func ForkBuild() bool {
	return os.Getenv(EnvFork) == "true"
}

// KcpSource is where the kcp build of the run comes from, or UnknownSource when the run does
// not say.
func KcpSource() string {
	if source := os.Getenv(EnvSource); source != "" {
		return source
	}
	return UnknownSource
}

// kcp --version prints "kcp version v1.36.0+kcp-v0.33.0-29-g4ac7658dd9ffef" for an image
// built between tags and "kcp version v1.33.1+kcp-v0.32.3" at a tag.
var kcpVersionPattern = regexp.MustCompile(`kcp-v(\d+\.\d+)\.(\d+)(?:-\d+-g([0-9a-f]+))?`)

// VersionLabel turns kcp --version output into the label a results file carries: the minor
// plus the short commit for an image build, the full version at a tag.
func VersionLabel(output string) (string, bool) {
	m := kcpVersionPattern.FindStringSubmatch(output)
	if m == nil {
		return "", false
	}
	minor, patch, commit := m[1], m[2], m[3]
	if commit == "" {
		return minor + "." + patch, true
	}
	if len(commit) > shortCommitLength {
		commit = commit[:shortCommitLength]
	}
	return minor + "-" + commit, true
}

// KcpVersionLabel is KCP_VERSION_LABEL when set, otherwise what the kcp binary in the assets
// directory reports, otherwise DefaultVersionLabel.
func KcpVersionLabel(ctx context.Context) string {
	if label := os.Getenv(EnvVersionLabel); label != "" {
		return label
	}
	cwd, err := os.Getwd()
	if err != nil {
		return DefaultVersionLabel
	}
	assets, err := harness.DefaultAssetsDir(cwd)
	if err != nil {
		return DefaultVersionLabel
	}
	ctx, cancel := context.WithTimeout(ctx, versionProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, filepath.Join(assets, "kcp"), "--version").Output()
	if err != nil {
		return DefaultVersionLabel
	}
	label, ok := VersionLabel(string(out))
	if !ok {
		return DefaultVersionLabel
	}
	return label
}

// MarkdownTable renders header and rows as a pipe table, one line per row.
func MarkdownTable(header []string, rows [][]string) string {
	var b strings.Builder
	writeRow := func(cells []string) {
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	writeRow(header)
	b.WriteString("|" + strings.Repeat("---|", len(header)) + "\n")
	for _, row := range rows {
		writeRow(row)
	}
	return b.String()
}

// UpsertSection replaces the "## title" section of a markdown document, or appends it, so
// that every test owns one section of the results file and a rerun of a single test
// refreshes only its own observations.
func UpsertSection(existing, title, body string) string {
	section := sectionPrefix + title + "\n\n" + strings.TrimRight(body, "\n") + "\n"
	start := sectionStart(existing, title)
	if start < 0 {
		if existing == "" {
			return section
		}
		return strings.TrimRight(existing, "\n") + "\n\n" + section
	}
	end := nextSectionStart(existing, start+len(sectionPrefix))
	if end < 0 {
		return existing[:start] + section
	}
	return existing[:start] + section + "\n" + existing[end:]
}

func sectionStart(doc, title string) int {
	heading := sectionPrefix + title + "\n"
	if strings.HasPrefix(doc, heading) {
		return 0
	}
	i := strings.Index(doc, "\n"+heading)
	if i < 0 {
		return -1
	}
	return i + 1
}

func nextSectionStart(doc string, from int) int {
	i := strings.Index(doc[from:], "\n"+sectionPrefix)
	if i < 0 {
		return -1
	}
	return from + i + 1
}

// RecordBindGroups writes body under title in results/bind-groups-<version>.md of this
// module and returns the file's path.
func RecordBindGroups(version, title, body string) (string, error) {
	return Record(BindGroupsResults, version, title, body)
}

// Record writes body under title in results/<stem>-<version>.md of this module and returns
// the file's path.
func Record(stem, version, title, body string) (string, error) {
	root, err := moduleRoot()
	if err != nil {
		return "", fmt.Errorf("locating the results directory: %w", err)
	}
	dir := filepath.Join(root, resultsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, stem+"-"+version+".md")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(UpsertSection(string(existing), title, body)), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}
	return path, nil
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("getting working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, moduleMarker)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s above %s", moduleMarker, dir)
		}
		dir = parent
	}
}
