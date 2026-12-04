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

package marketplace_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.platform-mesh.io/contrib/poc/bind-groups/marketplace"
)

type fakePolicies struct {
	policies []marketplace.Policy
	err      error
}

func (f *fakePolicies) List(context.Context) ([]marketplace.Policy, error) {
	return f.policies, f.err
}

type fakeProviders struct {
	grants     map[string]marketplace.Grant
	applied    []string
	removed    []string
	grantedErr error
	refuse     string
}

func newFakeProviders(grants ...marketplace.Grant) *fakeProviders {
	f := &fakeProviders{grants: map[string]marketplace.Grant{}}
	for _, grant := range grants {
		f.grants[fakeKey(grant)] = grant
	}
	return f
}

func fakeKey(grant marketplace.Grant) string {
	return grant.ProviderCluster + "/" + grant.Name()
}

func (f *fakeProviders) Granted(context.Context) ([]marketplace.Grant, error) {
	if f.grantedErr != nil {
		return nil, f.grantedErr
	}
	granted := make([]marketplace.Grant, 0, len(f.grants))
	for _, grant := range f.grants {
		granted = append(granted, grant)
	}
	return granted, nil
}

func (f *fakeProviders) Apply(_ context.Context, grant marketplace.Grant) error {
	if grant.ProviderCluster == f.refuse {
		return errors.New("forbidden")
	}
	f.applied = append(f.applied, fakeKey(grant))
	f.grants[fakeKey(grant)] = grant
	return nil
}

func (f *fakeProviders) Remove(_ context.Context, grant marketplace.Grant) error {
	f.removed = append(f.removed, fakeKey(grant))
	delete(f.grants, fakeKey(grant))
	return nil
}

func accountPolicy(name, provider string, clusters ...string) marketplace.Policy {
	policy := marketplace.Policy{
		Cluster: "org1",
		Name:    name,
		Spec: marketplace.PolicySpec{
			Exports: []marketplace.ExportRule{{Export: marketplace.ExportReference{Path: provider, Name: "datablaps"}, Bind: marketplace.Allow}},
		},
	}
	for _, cluster := range clusters {
		policy.Spec.Subjects = append(policy.Spec.Subjects, marketplace.Subject{Cluster: cluster})
	}
	return policy
}

func TestReconcileWritesTheGrantOfANewPolicyIntoTheProviderWorkspace(t *testing.T) {
	policy := accountPolicy("engineering", "prov1", "acc1")
	providers := newFakeProviders()
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{policy}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.NoError(t, err)
	require.Equal(t, marketplace.Grants(policy)[0], providers.grants["prov1/marketplace:org1:engineering:datablaps"])
}

func TestReconcileLeavesAGrantThatAlreadyNamesTheGroupsOfItsPolicyAlone(t *testing.T) {
	policy := accountPolicy("engineering", "prov1", "acc1")
	providers := newFakeProviders(marketplace.Grants(policy)...)
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{policy}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.NoError(t, err)
	require.Empty(t, providers.applied)
	require.Empty(t, providers.removed)
}

func TestReconcileWritesAGrantAgainWhenItsPolicyNamesOtherSubjects(t *testing.T) {
	before := accountPolicy("engineering", "prov1", "acc1")
	after := accountPolicy("engineering", "prov1", "acc1", "acc2")
	providers := newFakeProviders(marketplace.Grants(before)...)
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{after}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"system:cluster:acc1", "system:cluster:acc2"}, providers.grants["prov1/marketplace:org1:engineering:datablaps"].Groups)
	require.Empty(t, providers.removed)
}

func TestReconcileRemovesTheGrantOfAPolicyThatIsGone(t *testing.T) {
	kept := accountPolicy("engineering", "prov1", "acc1")
	gone := accountPolicy("sales", "prov1", "acc2")
	providers := newFakeProviders(append(marketplace.Grants(kept), marketplace.Grants(gone)...)...)
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{kept}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"prov1/marketplace:org1:sales:datablaps"}, providers.removed)
	require.Contains(t, providers.grants, "prov1/marketplace:org1:engineering:datablaps")
}

func TestReconcileRemovesTheGrantOfAPolicyThatNoLongerAllowsTheBind(t *testing.T) {
	policy := accountPolicy("engineering", "prov1", "acc1")
	providers := newFakeProviders(marketplace.Grants(policy)...)
	policy.Spec.Exports[0].Bind = ""
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{policy}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.NoError(t, err)
	require.Empty(t, providers.grants)
}

func TestReconcileRemovesNothingWhenThePoliciesCannotBeListed(t *testing.T) {
	policy := accountPolicy("engineering", "prov1", "acc1")
	providers := newFakeProviders(marketplace.Grants(policy)...)
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{err: errors.New("unreachable")}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.ErrorContains(t, err, "unreachable")
	require.Empty(t, providers.removed)
}

func TestReconcileWritesNothingWhenTheGrantsCannotBeListed(t *testing.T) {
	policy := accountPolicy("engineering", "prov1", "acc1")
	providers := newFakeProviders()
	providers.grantedErr = errors.New("unreachable")
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{policy}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.ErrorContains(t, err, "unreachable")
	require.Empty(t, providers.applied)
}

func TestReconcileStillWritesTheOtherGrantsWhenOneProviderWorkspaceRefuses(t *testing.T) {
	refused := accountPolicy("engineering", "prov1", "acc1")
	written := accountPolicy("sales", "prov2", "acc2")
	providers := newFakeProviders()
	providers.refuse = "prov1"
	reconciler := marketplace.Reconciler{Policies: &fakePolicies{policies: []marketplace.Policy{refused, written}}, Providers: providers}

	err := reconciler.Reconcile(t.Context())

	require.ErrorContains(t, err, "writing marketplace:org1:engineering:datablaps into provider workspace prov1")
	require.Contains(t, providers.grants, "prov2/marketplace:org1:sales:datablaps")
}

func TestRunReconcilesUntilItsContextIsDoneAndReportsEveryFailure(t *testing.T) {
	policies := &fakePolicies{err: errors.New("unreachable")}
	ctx, cancel := context.WithCancel(t.Context())
	reported := make(chan error, 1)
	done := make(chan struct{})
	reconciler := marketplace.Reconciler{Policies: policies, Providers: newFakeProviders()}

	go func() {
		defer close(done)
		reconciler.Run(ctx, time.Millisecond, func(err error) {
			select {
			case reported <- err:
			default:
			}
		})
	}()
	err := <-reported
	cancel()

	require.ErrorContains(t, err, "unreachable")
	require.Eventually(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}, time.Second, time.Millisecond, "Run must return once its context is done")
}
