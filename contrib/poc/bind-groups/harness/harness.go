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
	"context"
	"fmt"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/kcp-dev/multicluster-provider/envtest"
)

// Harness is a running sharded kcp: front proxy on 6443, shard n on 6444+n, cache server
// on 8012. Ports are fixed by sharded-test-server, so one Harness runs per host at a time.
type Harness struct {
	sharded     *envtest.Sharded
	workDir     string
	ports       []string
	stopTimeout time.Duration
}

const defaultStopTimeout = 20 * time.Second

// Run starts a sharded kcp as opts says and blocks until the front proxy is ready. The
// caller stops it with Stop.
func Run(ctx context.Context, opts Options) (*Harness, error) {
	opts, err := opts.withDefaults()
	if err != nil {
		return nil, err
	}
	if err := checkBinaries(opts.AssetsDir); err != nil {
		return nil, err
	}
	if err := exportBinaries(opts.AssetsDir); err != nil {
		return nil, err
	}

	ports := Ports(opts.NumberOfShards)
	if err := waitForPortsFree(ctx, ports, startPortsFreeWait); err != nil {
		return nil, fmt.Errorf("before starting sharded kcp: %w", err)
	}

	sharded := &envtest.Sharded{
		NumberOfShards: opts.NumberOfShards,
		WorkDir:        opts.WorkDir,
		ExtraArgs:      ExtraArgs(opts),
		StartTimeout:   opts.StartTimeout,
		StopTimeout:    opts.StopTimeout,
	}
	if err := sharded.Start(ctx); err != nil {
		return nil, fmt.Errorf("starting sharded kcp in %s: %w", opts.WorkDir, err)
	}
	stopTimeout := opts.StopTimeout
	if stopTimeout == 0 {
		stopTimeout = defaultStopTimeout
	}
	return &Harness{
		sharded:     sharded,
		workDir:     opts.WorkDir,
		ports:       ports,
		stopTimeout: stopTimeout,
	}, nil
}

// Start is Run for tests: it fails the test when kcp does not come up and stops it on
// cleanup.
func Start(tb testing.TB, opts Options) *Harness {
	tb.Helper()
	h, err := Run(tb.Context(), opts)
	if err != nil {
		tb.Fatalf("starting the kcp harness: %v", err)
	}
	tb.Cleanup(func() {
		if err := h.Stop(); err != nil {
			tb.Errorf("stopping the kcp harness: %v", err)
		}
	})
	return h
}

// AdminConfig is a copy of the kcp-admin client config against the front proxy.
func (h *Harness) AdminConfig() *rest.Config {
	return rest.CopyConfig(h.sharded.Config())
}

// WorkDir holds the .kcp* directories sharded-test-server writes.
func (h *Harness) WorkDir() string {
	return h.workDir
}

// Stop terminates sharded-test-server and its children and returns once every fixed
// port is released, so a following Run does not collide with a child still shutting down.
// It is idempotent.
func (h *Harness) Stop() error {
	if err := h.sharded.Stop(); err != nil {
		return fmt.Errorf("stopping sharded kcp in %s: %w", h.workDir, err)
	}
	if err := waitForPortsFree(context.Background(), h.ports, h.stopTimeout); err != nil {
		return fmt.Errorf("after stopping sharded kcp in %s: %w", h.workDir, err)
	}
	return nil
}

func waitForPortsFree(ctx context.Context, ports []string, bound time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	return WaitForPortsFree(ctx, ports)
}
