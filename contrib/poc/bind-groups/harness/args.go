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

package harness

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	proxyFlagPrefix = "--proxy-"
	shardFlagPrefix = "--shard-"
)

// ExtraArgs renders the sharded-test-server flags for opts. sharded-test-server strips the
// --proxy- and --shard- prefixes and hands the rest to the front proxy and to every shard,
// so each flag must be a single key=value argument.
func ExtraArgs(opts Options) []string {
	var args []string
	if gates := renderFeatureGates(opts.ProxyFeatureGates); gates != "" {
		args = append(args, proxyFlagPrefix+"feature-gates="+gates)
	}
	if gates := renderFeatureGates(opts.ShardFeatureGates); gates != "" {
		args = append(args, shardFlagPrefix+"feature-gates="+gates)
	}
	for _, arg := range opts.ExtraProxyArgs {
		args = append(args, proxyFlagPrefix+strings.TrimLeft(arg, "-"))
	}
	for _, arg := range opts.ExtraShardArgs {
		args = append(args, shardFlagPrefix+strings.TrimLeft(arg, "-"))
	}
	return args
}

func renderFeatureGates(gates map[string]bool) string {
	names := slices.Sorted(maps.Keys(gates))
	rendered := make([]string, 0, len(names))
	for _, name := range names {
		rendered = append(rendered, fmt.Sprintf("%s=%t", name, gates[name]))
	}
	return strings.Join(rendered, ",")
}
