# bind-groups PoC

How a Platform Mesh org gets to bind a provider's APIExport from every workspace below it, with
kcp deciding the bind. The PoC plays the flow end to end against a real kcp. It is a Go module of
its own and is never imported by a component.

## The flow, from the Platform Mesh side

Four parties, one object each. Only the third is Platform Mesh code.

```mermaid
sequenceDiagram
    participant O as org admin
    participant M as marketplace service
    participant P as provider workspace
    participant U as user in an account
    O->>O: MarketplacePolicy in the org:<br/>these workspaces may bind these APIExports
    M->>O: reads the policy (virtual workspace of its APIExport)
    M->>P: writes ClusterRole + ClusterRoleBinding<br/>(permission claim the provider accepted)
    U->>U: creates an APIBinding in the account
    U-->>P: kcp APIBinding admission: may this user bind the APIExport?
    P-->>U: RBAC in the provider workspace answers
```

1. **A provider** has an APIExport in its workspace. The workspace binds the marketplace's
   APIExport `marketplace-providers.platform-mesh.io` and accepts its permission claims on
   `clusterroles` and `clusterrolebindings`. That is the provider's consent to the next steps.
2. **An org admin** writes a MarketplacePolicy in the org workspace:

   ```yaml
   apiVersion: marketplace.platform-mesh.io/v1alpha1
   kind: MarketplacePolicy
   metadata:
     name: engineering
   spec:
     subjects:                          # who
     - cluster: 1rdv7jakaq9aqkm5        # one workspace, by logical cluster ID
     exports:                           # may do what with which APIExport
     - export:
         path: 380fyhs8yg3ni9bm         # the provider workspace, by logical cluster ID
         name: offer
       bind: allow
   ```

3. **The marketplace service** reconciles the policy into RBAC in the provider workspace: per
   APIExport one ClusterRole for the verb `bind`, and one ClusterRoleBinding that gives it to
   one group per subject.

   ```yaml
   apiVersion: rbac.authorization.k8s.io/v1
   kind: ClusterRole
   metadata:
     name: marketplace:2pw921ycs08jqacq:engineering:offer   # marketplace:<org cluster>:<policy>:<export>
   rules:
   - apiGroups: [apis.kcp.io]
     resources: [apiexports]
     resourceNames: [offer]
     verbs: [bind]
   ---
   apiVersion: rbac.authorization.k8s.io/v1
   kind: ClusterRoleBinding
   metadata:
     name: marketplace:2pw921ycs08jqacq:engineering:offer
   subjects:
   - kind: Group
     apiGroup: rbac.authorization.k8s.io
     name: system:cluster:1rdv7jakaq9aqkm5                   # the group kcp gives the requester
   roleRef:
     apiGroup: rbac.authorization.k8s.io
     kind: ClusterRole
     name: marketplace:2pw921ycs08jqacq:engineering:offer
   ```

4. **A user** in an account creates an APIBinding. kcp's APIBinding admission asks the provider
   workspace whether the user may `bind` the APIExport, and the RBAC from step 3 answers.

The marketplace decides no bind. It runs no authorization webhook, holds no admin credential and
keeps no copy of the workspace tree. Authorization stays in kcp and its RBAC.

## The open point: which group the ClusterRoleBinding can name

The marketplace can only grant to a group that kcp gives the requester. A user who logs in
through a WorkspaceAuthenticationConfiguration (WAC) is scoped to the workspace it logged in to,
and outside that workspace kcp matches it only as the group `system:cluster:<ID>` of that one
workspace. A MarketplacePolicy has three notations for a subject, and each needs a group of its
own:

| Subject in the policy | Meaning | Group in the ClusterRoleBinding | kcp gives a requester this group |
|---|---|---|---|
| `cluster: "<ID>"` | one workspace | `system:cluster:<ID>` | today |
| `path: "<path>:*"` | a workspace and everything below it, by path | `system:kcp:binding:path:<path>` | with the change on `poc/bind-path-groups` |
| `cluster: "<ID>:*"` | a workspace and everything below it, by logical cluster ID | `system:cluster-subtree:<ID>` | with the change on `poc/bind-subtree-groups` |

On stock kcp only the first line exists. An org admin who wants to allow the whole org has to
name every account, and every account created later needs the policy changed, or the marketplace
needs a controller that follows the workspace tree and rewrites the ClusterRoleBinding. With
either kcp change the marketplace translates one subject into one group and is done: an account
created later is covered with nothing reconciled.

In the code this is one function, `GroupFor` in `marketplace/subject.go`. On `poc/bind-groups` it
knows the first line. Each of the two branches adds its own line and nothing else on the Platform
Mesh side.

## This branch: path groups

The scenario, `TestBobBindsWhatAMarketplacePolicyNamingHisOrgAndEverythingBelowItAllows`:

1. The org admin writes one MarketplacePolicy whose only subject is `path: "root:orgs:acme-corp:*"`.
2. The marketplace writes one ClusterRoleBinding naming `system:kcp:binding:path:root:orgs:acme-corp`.
3. bob creates an APIBinding in his account. It must be admitted.
4. An account is created in the org afterwards, and nothing else changes. bob creates an
   APIBinding there. It must be admitted.

The test asserts both binds are admitted. On stock kcp nothing gives bob the group, so both binds
are refused and the test fails. With the kcp change it passes. kcp's answers on both builds are in
[`results/scenario.md`](results/scenario.md).

### The kcp change

The kcp change is one commit on `brsmnv/kcp`, branch `poc/apibinding-path-groups`.

- **APIBinding admission** checks the `bind` permission for the requester as before. When that is
  refused, it checks a second time, for a user that has no name and holds only one group
  `system:kcp:binding:path:<prefix>` per prefix of the path of the workspace the APIBinding is
  created in. For `root:orgs:acme-corp:department` these are the groups of `root`, `root:orgs`,
  `root:orgs:acme-corp` and `root:orgs:acme-corp:department`. The path is read from `kcp.io/path`
  on the workspace's LogicalCluster.
- **The front proxy** drops every group that starts with `system:kcp:binding:` from incoming
  requests, so nobody can assert a path group.

For the marketplace this is one case in `GroupFor` (`marketplace/subject.go`): the subject
`path: "root:orgs:acme-corp:*"` of a MarketplacePolicy becomes the group
`system:kcp:binding:path:root:orgs:acme-corp`. It needs no lookup, since the policy already
holds the path, and nothing has to happen when an account is created.

The ClusterRoleBinding that allows an org and everything below it:

```yaml
kind: ClusterRoleBinding
subjects:
- kind: Group
  apiGroup: rbac.authorization.k8s.io
  name: system:kcp:binding:path:root:orgs:acme-corp
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: bind-offer    # verb bind on apiexports, resourceNames [offer]
```

### The other tests on this branch

They test the kcp change by itself, with a ClusterRoleBinding written by hand, and run only
against kcp with the change. `task test-e2e-fork` runs them together with the scenario and the
test of `poc/bind-groups`; go test's verdict is in [`results/all-tests.txt`](results/all-tests.txt).

| Test | Claim |
|---|---|
| `TestBobThroughTheWACBindsWhileAClusterRoleBindingNamesAPathGroup` | the path group of bob's account, of his org, of `root:orgs` and of `root` admit him; the other org, a string prefix that ends inside a path segment, and a path below his account do not |
| `TestBobThroughTheWACInAnAccountNestedInAnAccountBindsWhileAClusterRoleBindingNamesAPathGroup` | from an account nested in an account, the path group of the parent account and of the org admit him |
| `TestOnTwoShardsBobThroughTheWACBindsWhileAClusterRoleBindingNamesThePathGroupOfHisOrg` | the same with the provider and the org on another shard than the account |
| `TestBobsBindAfterTheClusterRoleBindingNamingThePathGroupOfHisOrgIsDeleted` | after the ClusterRoleBinding is deleted, bob's bind is refused |
| `TestABinderWithoutAScopeExtraAssertsAPathGroupInItsOwnClientCertificate` | a client certificate that asserts a path group gets nothing from it: the front proxy drops the group |
| `TestBobThroughTheWACSendsAWarrantCarryingAPathGroupByImpersonatingHimself` | a warrant bob sends himself, carrying a path group, gets him nothing |
| `TestAnAccountAdminPatchesKcpPathOnTheAccountsLogicalCluster` | an admin of an account cannot change `kcp.io/path`, the value the path groups are built from |

What follows from the design and is not measured here:

- The grant names a path, not a workspace. A workspace deleted and created again at the same
  path is covered by the grant of the old one.
- Only the `bind` check of APIBinding admission knows the path groups. Other RBAC rules cannot
  use them, and the `bind` check kcp makes for the default APIBindings of a WorkspaceType does
  not know them.

## The test of `poc/bind-groups`

`TestBobBindsWhatAMarketplacePolicyNamingAccountsByClusterIDAllows` plays the flow with what
stock kcp offers, in four steps:

1. The policy names bob's account by cluster ID. The marketplace writes a ClusterRoleBinding
   naming `system:cluster:<account ID>`, and bob's bind from that account is admitted.
2. An account is created in the org afterwards. bob's bind from it is refused.
3. The org admin adds the new account to the policy. bob's bind from it is admitted.
4. The org admin deletes the policy. The ClusterRole and the ClusterRoleBinding are gone, and
   bob's bind is refused.

Step 2 is the problem this branch solves.

## Branches

`poc/bind-groups` is the setup and nothing else. Each way to allow an org and everything below it
lives on a branch of its own on top of it. The kcp change is not in this repository: each branch
names a branch of a kcp fork, and the tasks fetch and build it.

| Branch | kcp change it builds | What the ClusterRoleBinding names |
|---|---|---|
| `poc/bind-groups` | none | Group `system:cluster:<ID>`, one workspace |
| `poc/bind-path-groups` | `brsmnv/kcp`, branch `poc/apibinding-path-groups` | Group `system:kcp:binding:path:<path>`, a workspace and everything below it by path |
| `poc/bind-subtree-groups` | `brsmnv/kcp`, branch `poc/cluster-subtree-groups`, which builds against `brsmnv/kubernetes`, branch `poc/cluster-subtree-groups` | Group `system:cluster-subtree:<ID>`, a workspace and everything below it by logical cluster ID |

Stock kcp is `kcp-dev/kcp` at the commit both changes are based on (`KCP_STOCK_REF` in the
Taskfile).

## Run

```bash
task test              # unit tests, no kcp needed
task build-stock       # fetch stock kcp into .fork/upstream and build it
task build-fork        # fetch kcp with the change into .fork/path-groups and build it
task scenario-stock    # the scenario against stock kcp: fails, both binds refused
task scenario-fork     # the scenario against kcp with the change: passes
task test-e2e-fork     # every live test against kcp with the change
task stop              # stop kcp processes a killed run left behind
```

The two scenario tasks write `results/scenario.md`, one section per build. `task test-e2e-fork`
writes `results/all-tests.txt`.

A build task fetches its branch again every time, so the binaries follow the branch. Every live
test starts and stops a kcp of its own: front proxy, one or two shards, cache server.

## How the live tests work

- **The requester** is bob, a real JWT from a mock OIDC issuer, mapped by a WAC attached to the
  `account` WorkspaceType. He goes through the front proxy like any user.
- **The marketplace service** runs in the test process as a user with a client certificate. It
  holds no admin credential: its only grants are workspace access and `apiexports/content` on
  its own two APIExports.
- **A refusal has to hold.** A step that expects a refusal repeats the bind until it is refused
  and then for two more seconds, so an answer given before kcp has seen the grant does not pass.

## What the marketplace stand-in leaves out

`marketplace/` is not the marketplace service. It is the smallest reconciler that plays step 3.

- It lists every 250ms instead of watching.
- It believes the policy. It does not check that the subjects lie in the policy's own org, or
  that the provider offered the APIExport. Both checks belong to the real service.
- It carries `see` and does nothing with it. Listing what a workspace may see is a separate read
  path and needs nothing from kcp.
- The org and the provider workspace bind the marketplace's APIExports by hand. In Platform Mesh
  the WorkspaceTypes `org` and `provider` would bind them by default.
- The org admin is the admin credential of the test.
- It works through the first virtual workspace URL of each APIExport, which is enough on one
  shard.

## Layout

| Path | Job |
|---|---|
| `harness/` | Starts and stops a sharded kcp through `envtest.Sharded` of `kcp-dev/multicluster-provider`; hands out the admin config and client certificates signed by the harness client CA |
| `issuer/` | The mock OIDC issuer over TLS with a throwaway CA |
| `marketplace/` | The stand-in for the marketplace service: the kind MarketplacePolicy, the translation of a subject into a group (`subject.go`), the ClusterRole and ClusterRoleBinding of a grant, and the reconciler with its two clients for the virtual workspaces |
| `fixtures/` | The objects the tests assume: the provider workspace, the WorkspaceTypes `org` and `account`, the tree under `root:orgs` (optionally placed on chosen shards), the WAC, bob's own RBAC as plain manifests in `fixtures/rbac/`, and the marketplace's workspace, APIExports and APIBindings as plain manifests in `fixtures/marketplace/` |
| `binder/` | How kcp spells bob's identity, free of kcp imports: the extras kcp reads, the group names, and the impersonation headers of a requester that sends extras or a warrant itself |
| `steps/` | The live tests behind the build tag `poc` (`*_poc_test.go`), their helpers, and the writer of `results/scenario.md` |
| `results/` | What the last runs answered |

`go.work` in this directory holds `use .` only, so the root `go.work` never sees this module.

## Trying another way

1. Put the kcp change on a branch of a kcp fork, based on `KCP_STOCK_REF`.
2. Branch off `poc/bind-groups`.
3. Teach the marketplace the group your change gives a requester: one case in `GroupFor` in
   `marketplace/subject.go`.
4. Write the scenario as a test: a policy with the new subject notation, and bob binding from his
   account and from an account created afterwards. It asserts what should happen, so it fails on
   stock kcp and passes with the change.
5. Add tasks that build the fork and run the scenario against both builds. Either of the two
   branches shows how.
