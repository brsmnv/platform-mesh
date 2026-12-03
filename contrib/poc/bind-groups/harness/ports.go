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
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	loopbackHost       = "127.0.0.1"
	frontProxyPort     = 6443
	firstShardPort     = 6444
	cacheServerPort    = 8012
	cacheEtcdClient    = 8010
	cacheEtcdPeer      = 8011
	shardEtcdBase      = 2380
	portPollInterval   = 100 * time.Millisecond
	portDialTimeout    = 200 * time.Millisecond
	startPortsFreeWait = 10 * time.Second
)

// Ports lists every fixed listener sharded-test-server opens for numberOfShards shards:
// the front proxy, the cache server with its embedded etcd, then each shard with its
// embedded etcd (ports as in kcp's cmd/sharded-test-server shard.go and cache.go).
func Ports(numberOfShards int) []string {
	addrs := []string{
		loopback(frontProxyPort),
		loopback(cacheServerPort), loopback(cacheEtcdClient), loopback(cacheEtcdPeer),
	}
	for n := range numberOfShards {
		addrs = append(addrs,
			loopback(firstShardPort+n),
			loopback(shardEtcdBase+n*2-1),
			loopback(shardEtcdBase+n*2),
		)
	}
	return addrs
}

// WaitForPortsFree polls until no address accepts a TCP connection. envtest returns from
// Stop when sharded-test-server itself has exited, while its children still hold their
// ports for a moment, so the next Run must wait for them.
func WaitForPortsFree(ctx context.Context, addrs []string) error {
	ticker := time.NewTicker(portPollInterval)
	defer ticker.Stop()
	for {
		busy := busyAddrs(addrs)
		if len(busy) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("ports still in use, a previous kcp is still shutting down or running: %s: %w", strings.Join(busy, ", "), ctx.Err())
		case <-ticker.C:
		}
	}
}

func busyAddrs(addrs []string) []string {
	var busy []string
	for _, addr := range addrs {
		conn, err := net.DialTimeout("tcp", addr, portDialTimeout)
		if err != nil {
			continue
		}
		// The probe connected, so the port is busy whatever Close reports.
		_ = conn.Close()
		busy = append(busy, addr)
	}
	return busy
}

func loopback(port int) string {
	return net.JoinHostPort(loopbackHost, strconv.Itoa(port))
}
