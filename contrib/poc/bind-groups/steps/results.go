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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// EnvFork is set to true by the tasks that run against a kcp build carrying the change
	// under test.
	EnvFork = "KCP_FORK"
	// EnvSource says where the kcp build of a run comes from. The results page repeats it, so
	// the page can be read without knowing which task wrote it.
	EnvSource = "KCP_SOURCE"
	// UnknownSource stands in for EnvSource when a run does not set it.
	UnknownSource = "not stated by the run"

	// ScenarioResults is the page the scenario writes, one section per kcp build.
	ScenarioResults = "scenario.md"

	resultsDirName = "results"
	sectionPrefix  = "## "
	moduleMarker   = "go.mod"
)

// ForkBuild reports whether the run is against a kcp build that carries the change under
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
// that a run against one kcp build refreshes its own section and leaves the other build's.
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

// RecordScenario writes body under title in results/scenario.md of this module and returns
// the file's path.
func RecordScenario(title, body string) (string, error) {
	root, err := moduleRoot()
	if err != nil {
		return "", fmt.Errorf("locating the results directory: %w", err)
	}
	dir := filepath.Join(root, resultsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, ScenarioResults)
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
