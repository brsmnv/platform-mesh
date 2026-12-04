# bind-groups PoC

How a Platform Mesh org gets to bind a provider's APIExport from every workspace below it, with
kcp deciding the bind. The PoC plays the flow end to end against a real kcp and measures which
group kcp has to give a requester for it to work. It is a Go module of its own and is never
imported by a component.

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

### The open point: which group the ClusterRoleBinding can name

The marketplace can only grant to a group that kcp gives the requester. A MarketplacePolicy has
three notations for a subject, and each needs a group of its own:

| Subject in the policy | Meaning | Group in the ClusterRoleBinding | kcp gives a requester this group |
|---|---|---|---|
| `cluster: "<ID>"` | one workspace | `system:cluster:<ID>` | today |
| `path: "<path>:*"` | a workspace and everything below it, by path | `system:kcp:binding:path:<path>` | with the change on `poc/bind-path-groups` |
| `cluster: "<ID>:*"` | a workspace and everything below it, by logical cluster ID | `system:cluster-subtree:<ID>` | with the change on `poc/bind-subtree-groups` |

On stock kcp only the first row exists. An org admin who wants to allow the whole org has to name
every account, and every account created later needs the policy changed, or the marketplace
needs a controller that follows the workspace tree and rewrites the ClusterRoleBinding. With
either kcp change the marketplace translates one subject into one group and is done: an account
created later is covered with nothing reconciled.

In the code this is one function, `GroupFor` in `marketplace/subject.go`. On `poc/bind-groups` it
knows the first row. Each of the two branches adds its own row and nothing else on the Platform
Mesh side.

### The tests of the flow

| Test | Claim |
|---|---|
| `TestBobBindsWhatAMarketplacePolicyNamingAccountsByClusterIDAllows` | The whole flow with `cluster: "<ID>"` subjects, the same on every build: the policy becomes a ClusterRoleBinding and bob's bind is admitted; from an account created afterwards he is refused until the org admin adds that account to the policy; deleting the policy removes the grant |
| `TestBobBindsWhatAMarketplacePolicyNamingHisOrgAndEverythingBelowItAllows` | One subject for the org and everything below it, by ID and by path. On this branch the marketplace has no group to name for either, so the ClusterRoleBinding has no subject and bob is refused, from his account and from one created afterwards |

### What the marketplace stand-in leaves out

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

## The question for kcp

When a user creates an APIBinding, kcp's APIBinding admission asks the workspace of the APIExport
whether that user may `bind` it: a SubjectAccessReview for verb `bind` on `apiexports/<export>`,
decided by the RBAC in the provider's workspace.

A user who logs in through a WorkspaceAuthenticationConfiguration (WAC) is scoped to the workspace
it logged in to. Outside that workspace kcp matches it only as the group `system:cluster:<ID>` of
that one workspace. So a provider can allow the bind for one workspace per RBAC subject.

Platform Mesh workspaces form a tree: orgs, accounts below them, accounts nested in accounts. A
provider wants to say "this org and everything below it" with one RBAC object, without a
controller that copies the tree into subjects and without a webhook. This PoC measures ways to get
there that need a change in kcp.

## Branches

Every way lives on a branch of its own, on top of this one. The kcp change is not in this
repository: each branch names a branch of a kcp fork, and the tasks fetch and build it.

| Branch | kcp change it builds | What the provider's ClusterRoleBinding names |
|---|---|---|
| `poc/bind-groups` | none: the test bed and the rows for stock kcp | Group `system:cluster:<ID>`, one workspace |
| `poc/bind-path-groups` | `brsmnv/kcp`, branch `poc/apibinding-path-groups` | Group `system:kcp:binding:path:<path>`, a workspace and everything below it by path |
| `poc/bind-subtree-groups` | `brsmnv/kcp`, branch `poc/cluster-subtree-groups`, which builds against `brsmnv/kubernetes`, branch `poc/cluster-subtree-groups` | Group `system:cluster-subtree:<ID>`, a workspace and everything below it by logical cluster ID |

Stock kcp, the build every row is compared against, is `kcp-dev/kcp` at the commit both changes
are based on (`KCP_STOCK_REF` in the Taskfile).

## Run

```bash
task test              # unit tests, no kcp needed
task build-stock       # fetch stock kcp into .fork/upstream and build it
task test-e2e-stock    # the live rows against stock kcp
task build-fork        # on a branch with a kcp change: fetch and build it into .fork/<name>
task test-e2e-fork     # the live rows against that build
task stop              # stop kcp processes a killed run left behind
```

One test: `task test-e2e-stock ADDITIONAL_COMMAND_ARGS='-run TestBobThroughTheWACBinds'`.

A build task fetches its branch again every time, so the binaries follow the branch. Every test
starts and stops a kcp of its own: front proxy, one or two shards, cache server.

## How a row works

- **The requester** is bob, a real JWT from a mock OIDC issuer, mapped by a WAC attached to the
  `account` WorkspaceType. He goes through the front proxy like any user. His own
  SelfSubjectReview is recorded, so the page shows the identity kcp built.
- **Each case has its own grant.** A case creates an APIExport of its own in the provider
  workspace, a ClusterRole `bind-<export>` that allows `bind` on that APIExport only, and a
  ClusterRoleBinding `bind-<export>` naming the subject under test. No case's grant allows
  another case's bind, and the cases do not depend on their order.
- **A refusal has to hold.** A case that expects a refusal repeats the bind until it is refused
  and then for two more seconds, so an answer given before kcp has seen the grant does not pass.
- **One test, two builds.** A row states what it expects on stock kcp and on the build with the
  change (`byBuild` in the test code). The same tests run against both, and a difference between
  expectation and answer fails the test. What a build cannot do is asserted, never skipped.
- **Results** are written by the tests into `results/bind-groups-<label>.md`, one page per build,
  one section per test, each with its preconditions and the answers kcp gave.

## The rows on this branch

They hold on every build and state the starting point.

| Test | Claim |
|---|---|
| `TestBobThroughTheWACBindsWhileAClusterRoleBindingNamesAClusterGroup` | `system:cluster:<ID>` admits bob for his own account and for no workspace above it |
| `TestBobsBindAfterTheClusterRoleBindingThatAdmittedItIsDeleted` | after the ClusterRoleBinding is deleted, bob's bind is refused; the page records how long kcp still admitted it |
| `TestBobsBindAfterTheDeletedClusterRoleBindingRepeatedFiveTimes` | the same, five times in a row, to show the spread |

## Layout

| Path | Job |
|---|---|
| `harness/` | Starts and stops a sharded kcp through `envtest.Sharded` of `kcp-dev/multicluster-provider`; hands out the admin config and client certificates signed by the harness client CA |
| `issuer/` | The mock OIDC issuer over TLS with a throwaway CA |
| `marketplace/` | The stand-in for the marketplace service: the kind MarketplacePolicy, the translation of a subject into a group (`subject.go`), the ClusterRole and ClusterRoleBinding of a grant, and the reconciler with its two clients for the virtual workspaces |
| `fixtures/` | The objects every row assumes: the provider workspace with the APIExport `offer`, the WorkspaceTypes `org` and `account`, the tree under `root:orgs` (optionally placed on chosen shards), the WAC, the RBAC of the bind check as plain manifests in `fixtures/rbac/`, and the marketplace's workspace, APIExports and APIBindings as plain manifests in `fixtures/marketplace/` |
| `binder/` | The identities a row can bind as, free of kcp imports: the extras kcp reads, the group spellings, and the impersonation headers of a requester that sends extras or a warrant itself |
| `steps/` | The live rows behind the build tag `poc` (`*_poc_test.go`), their shared helpers (`support_poc_test.go`, `binders_poc_test.go`, `marketplace_support_poc_test.go`), and the results page writer |
| `results/` | The pages the rows write |

`go.work` in this directory holds `use .` only, so the root `go.work` never sees this module.

## Trying another way

1. Put the kcp change on a branch of a kcp fork, based on `KCP_STOCK_REF`.
2. Branch off `poc/bind-groups` and set `KCP_FORK_NAME`, `KCP_FORK_REPO` and `KCP_FORK_REF` in
   the Taskfile.
3. Teach the marketplace the group your change gives a requester: one case in `GroupFor` in
   `marketplace/subject.go`. Then state in `steps/marketplace_poc_test.go` what the row of that
   subject notation expects on stock kcp and with the change.
4. Add the rows that test the kcp change by itself as a `*_poc_test.go` in `steps/`. The test for
   the cluster group is the smallest example. Besides bob through the WAC, the helpers offer a
   requester with a client certificate (`harness.UserConfig`), bob impersonating himself with
   extras or warrants of his choice (`selfImpersonating`, `impersonating`), and a tree spread over
   two shards (`twoShardSpec`), for the question of who can give themselves the new identity.
5. Run `task test-e2e-stock` and `task test-e2e-fork` and commit both results pages.
