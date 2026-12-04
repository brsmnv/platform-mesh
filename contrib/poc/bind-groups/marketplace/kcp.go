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
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	typedrbacv1 "k8s.io/client-go/kubernetes/typed/rbac/v1"
	"k8s.io/client-go/rest"

	"github.com/kcp-dev/logicalcluster/v3"
)

const clustersURLSegment = "/clusters/"

// PoliciesThrough reads the policies of every workspace that binds the policy APIExport,
// through that export's virtual workspace at exportURL. cfg is the marketplace's own
// identity, which needs apiexports/content on the export and nothing in any org.
func PoliciesThrough(cfg *rest.Config, exportURL string) (Policies, error) {
	client, err := dynamic.NewForConfig(at(cfg, exportURL, logicalcluster.Wildcard.String()))
	if err != nil {
		return nil, fmt.Errorf("building the client for %s: %w", exportURL, err)
	}
	return policiesClient{policies: client.Resource(PolicyGVR)}, nil
}

type policiesClient struct {
	policies dynamic.ResourceInterface
}

func (c policiesClient) List(ctx context.Context) ([]Policy, error) {
	list, err := c.policies.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	policies := make([]Policy, 0, len(list.Items))
	for i := range list.Items {
		policy, err := PolicyFrom(&list.Items[i])
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, nil
}

// ProvidersThrough reads and writes ClusterRoles and ClusterRoleBindings in every provider
// workspace that binds the providers APIExport and accepts its permission claims, through
// that export's virtual workspace at exportURL. cfg is the marketplace's own identity, which
// needs apiexports/content on the export and nothing in any provider workspace.
func ProvidersThrough(cfg *rest.Config, exportURL string) (Providers, error) {
	all, err := kubernetes.NewForConfig(at(cfg, exportURL, logicalcluster.Wildcard.String()))
	if err != nil {
		return nil, fmt.Errorf("building the client for %s: %w", exportURL, err)
	}
	return providersClient{cfg: cfg, exportURL: exportURL, all: all}, nil
}

type providersClient struct {
	cfg       *rest.Config
	exportURL string
	all       kubernetes.Interface
}

func (c providersClient) Granted(ctx context.Context) ([]Grant, error) {
	list, err := c.all.RbacV1().ClusterRoleBindings().List(ctx, metav1.ListOptions{LabelSelector: PolicyLabel})
	if err != nil {
		return nil, err
	}
	grants := make([]Grant, 0, len(list.Items))
	for i := range list.Items {
		binding := &list.Items[i]
		grants = append(grants, GrantFrom(binding.Annotations[logicalcluster.AnnotationKey], binding))
	}
	return grants, nil
}

func (c providersClient) Apply(ctx context.Context, grant Grant) error {
	rbac, err := c.in(grant.ProviderCluster)
	if err != nil {
		return err
	}
	if _, err := rbac.ClusterRoles().Create(ctx, grant.ClusterRole(), metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating the ClusterRole: %w", err)
	}
	wanted := grant.ClusterRoleBinding()
	current, err := rbac.ClusterRoleBindings().Get(ctx, wanted.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		if _, err := rbac.ClusterRoleBindings().Create(ctx, wanted, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("creating the ClusterRoleBinding: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the ClusterRoleBinding: %w", err)
	}
	current.Subjects = wanted.Subjects
	if _, err := rbac.ClusterRoleBindings().Update(ctx, current, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("updating the ClusterRoleBinding: %w", err)
	}
	return nil
}

func (c providersClient) Remove(ctx context.Context, grant Grant) error {
	rbac, err := c.in(grant.ProviderCluster)
	if err != nil {
		return err
	}
	// The ClusterRoleBinding goes last: Granted finds a grant by it, so a remove that fails
	// halfway is found and finished on the next pass.
	if err := rbac.ClusterRoles().Delete(ctx, grant.Name(), metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting the ClusterRole: %w", err)
	}
	if err := rbac.ClusterRoleBindings().Delete(ctx, grant.Name(), metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting the ClusterRoleBinding: %w", err)
	}
	return nil
}

func (c providersClient) in(cluster string) (typedrbacv1.RbacV1Interface, error) {
	client, err := kubernetes.NewForConfig(at(c.cfg, c.exportURL, cluster))
	if err != nil {
		return nil, fmt.Errorf("building the client for provider workspace %s: %w", cluster, err)
	}
	return client.RbacV1(), nil
}

func at(cfg *rest.Config, exportURL, cluster string) *rest.Config {
	scoped := rest.CopyConfig(cfg)
	scoped.Host = strings.TrimSuffix(exportURL, "/") + clustersURLSegment + cluster
	return scoped
}
