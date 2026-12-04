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

package harness_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/harness"
)

func TestExtraArgsRendersFlagsDeterministically(t *testing.T) {
	tests := []struct {
		name string
		opts harness.Options
		want []string
	}{
		{
			name: "no flags when nothing is set",
		},
		{
			name: "feature gates are rendered per component with sorted keys",
			opts: harness.Options{
				ProxyFeatureGates: map[string]bool{"WorkspaceAuthentication": true, "CacheAPIs": false},
				ShardFeatureGates: map[string]bool{"WorkspaceMounts": true, "WorkspaceAuthentication": true},
			},
			want: []string{
				"--proxy-feature-gates=CacheAPIs=false,WorkspaceAuthentication=true",
				"--shard-feature-gates=WorkspaceAuthentication=true,WorkspaceMounts=true",
			},
		},
		{
			name: "extra proxy and shard flags are prefixed for their component and appended last",
			opts: harness.Options{
				ProxyFeatureGates: map[string]bool{"WorkspaceAuthentication": true},
				ExtraProxyArgs:    []string{"--v=4", "-cors-allowed-origins=https://ui.local"},
				ExtraShardArgs:    []string{"--token-auth-file=/work/tokens.csv"},
			},
			want: []string{
				"--proxy-feature-gates=WorkspaceAuthentication=true",
				"--proxy-v=4",
				"--proxy-cors-allowed-origins=https://ui.local",
				"--shard-token-auth-file=/work/tokens.csv",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := harness.ExtraArgs(tc.opts)

			require.Equal(t, tc.want, got)
		})
	}
}

func TestDefaultAssetsDir(t *testing.T) {
	t.Run("TEST_KCP_ASSETS wins over the repository bin", func(t *testing.T) {
		repo := repoWithBin(t)
		t.Setenv("TEST_KCP_ASSETS", "/opt/kcp-0.33")

		got, err := harness.DefaultAssetsDir(filepath.Join(repo, "contrib", "poc"))

		require.NoError(t, err)
		require.Equal(t, "/opt/kcp-0.33", got)
	})

	t.Run("falls back to bin at the repository root above the start directory", func(t *testing.T) {
		repo := repoWithBin(t)
		t.Setenv("TEST_KCP_ASSETS", "")

		got, err := harness.DefaultAssetsDir(filepath.Join(repo, "contrib", "poc"))

		require.NoError(t, err)
		require.Equal(t, filepath.Join(repo, "bin"), got)
	})

	t.Run("no repository root above the start directory is an error", func(t *testing.T) {
		t.Setenv("TEST_KCP_ASSETS", "")

		_, err := harness.DefaultAssetsDir(t.TempDir())

		require.Error(t, err)
	})
}

func TestRunRefusesToStartWhenAKcpBinaryIsMissing(t *testing.T) {
	assets := t.TempDir()
	for _, name := range []string{"kcp", "kcp-front-proxy", "cache-server"} {
		require.NoError(t, os.WriteFile(filepath.Join(assets, name), []byte("#!/bin/sh\n"), 0o755))
	}

	h, err := harness.Run(t.Context(), harness.Options{AssetsDir: assets, WorkDir: t.TempDir()})

	require.Nil(t, h)
	require.ErrorContains(t, err, "sharded-test-server")
	require.ErrorContains(t, err, assets)
}

func TestPortsListsEveryFixedListenerOfShardedTestServer(t *testing.T) {
	tests := []struct {
		name   string
		shards int
		want   []string
	}{
		{
			name:   "one shard",
			shards: 1,
			want: []string{
				"127.0.0.1:6443",
				"127.0.0.1:8012", "127.0.0.1:8010", "127.0.0.1:8011",
				"127.0.0.1:6444", "127.0.0.1:2379", "127.0.0.1:2380",
			},
		},
		{
			name:   "two shards add the second shard and its etcd",
			shards: 2,
			want: []string{
				"127.0.0.1:6443",
				"127.0.0.1:8012", "127.0.0.1:8010", "127.0.0.1:8011",
				"127.0.0.1:6444", "127.0.0.1:2379", "127.0.0.1:2380",
				"127.0.0.1:6445", "127.0.0.1:2381", "127.0.0.1:2382",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := harness.Ports(tc.shards)

			require.Equal(t, tc.want, got)
		})
	}
}

func TestWaitForPortsFree(t *testing.T) {
	t.Run("returns as soon as the listener closes", func(t *testing.T) {
		listener := listenLoopback(t)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		go func() {
			time.Sleep(200 * time.Millisecond)
			if err := listener.Close(); err != nil {
				t.Errorf("closing the listener: %v", err)
			}
		}()

		err := harness.WaitForPortsFree(ctx, []string{listener.Addr().String()})

		require.NoError(t, err)
		require.NoError(t, ctx.Err(), "the wait must return before the deadline once the port is free")
	})

	t.Run("names the address still busy when the deadline passes", func(t *testing.T) {
		listener := listenLoopback(t)
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err := harness.WaitForPortsFree(ctx, []string{listener.Addr().String()})

		require.ErrorContains(t, err, listener.Addr().String())
	})

	t.Run("free addresses return at once", func(t *testing.T) {
		listener := listenLoopback(t)
		addr := listener.Addr().String()
		require.NoError(t, listener.Close())
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		err := harness.WaitForPortsFree(ctx, []string{addr})

		require.NoError(t, err)
	})
}

func listenLoopback(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("closing the listener: %v", err)
		}
	})
	return listener
}

func repoWithBin(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "bin"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "contrib", "poc"), 0o755))
	return repo
}
