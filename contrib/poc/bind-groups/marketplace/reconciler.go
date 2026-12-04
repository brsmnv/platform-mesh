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

package marketplace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Policies is where the marketplace reads the policies of every org from.
type Policies interface {
	List(ctx context.Context) ([]Policy, error)
}

// Providers is where the marketplace reads and writes its grants in provider workspaces.
type Providers interface {
	// Granted lists the grants the marketplace wrote, in every provider workspace.
	Granted(ctx context.Context) ([]Grant, error)
	Apply(ctx context.Context, grant Grant) error
	Remove(ctx context.Context, grant Grant) error
}

// Reconciler keeps the grants in the provider workspaces equal to what the policies say.
type Reconciler struct {
	Policies  Policies
	Providers Providers
}

type grantKey struct {
	providerCluster string
	name            string
}

// Reconcile writes every grant the policies ask for that is missing or names other groups,
// and removes every grant no policy asks for. A failure for one grant does not stop the
// others. Nothing is removed unless both listings succeeded.
func (r Reconciler) Reconcile(ctx context.Context) error {
	policies, err := r.Policies.List(ctx)
	if err != nil {
		return fmt.Errorf("listing the MarketplacePolicies: %w", err)
	}
	granted, err := r.Providers.Granted(ctx)
	if err != nil {
		return fmt.Errorf("listing the grants in the provider workspaces: %w", err)
	}
	existing := map[grantKey]Grant{}
	for _, grant := range granted {
		existing[keyOf(grant)] = grant
	}

	var errs []error
	wanted := map[grantKey]bool{}
	for _, policy := range policies {
		for _, grant := range Grants(policy) {
			key := keyOf(grant)
			wanted[key] = true
			if current, ok := existing[key]; ok && slices.Equal(current.Groups, grant.Groups) {
				continue
			}
			if err := r.Providers.Apply(ctx, grant); err != nil {
				errs = append(errs, fmt.Errorf("writing %s into provider workspace %s: %w", grant.Name(), grant.ProviderCluster, err))
			}
		}
	}
	for _, grant := range granted {
		if wanted[keyOf(grant)] {
			continue
		}
		if err := r.Providers.Remove(ctx, grant); err != nil {
			errs = append(errs, fmt.Errorf("removing %s from provider workspace %s: %w", grant.Name(), grant.ProviderCluster, err))
		}
	}
	return errors.Join(errs...)
}

// Run reconciles every interval until ctx is done and hands every failure to report. It
// lists instead of watching, which is enough for a PoC and keeps what a test sees simple.
func (r Reconciler) Run(ctx context.Context, interval time.Duration, report func(error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := r.Reconcile(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func keyOf(grant Grant) grantKey {
	return grantKey{providerCluster: grant.ProviderCluster, name: grant.Name()}
}
