# bind-groups PoC

A test bed that measures, against a real kcp, how a provider can allow the `bind` on an APIExport
for a whole part of the workspace tree. It is a Go module of its own and is never imported by a
component.

## The question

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
| `fixtures/` | The objects every row assumes: the provider workspace with the APIExport `offer`, the WorkspaceTypes `org` and `account`, the tree under `root:orgs` (optionally placed on chosen shards), the WAC, and the RBAC of the bind check as plain manifests in `fixtures/rbac/` |
| `binder/` | The identities a row can bind as, free of kcp imports: the extras kcp reads, the group spellings, and the impersonation headers of a requester that sends extras or a warrant itself |
| `steps/` | The live rows behind the build tag `poc` (`*_poc_test.go`), their shared helpers (`support_poc_test.go`, `binders_poc_test.go`), and the results page writer |
| `results/` | The pages the rows write |

`go.work` in this directory holds `use .` only, so the root `go.work` never sees this module.

## Trying another way

1. Put the kcp change on a branch of a kcp fork, based on `KCP_STOCK_REF`.
2. Branch off `poc/bind-groups` and set `KCP_FORK_NAME`, `KCP_FORK_REPO` and `KCP_FORK_REF` in
   the Taskfile.
3. Add the rows as a `*_poc_test.go` in `steps/`. The test for the cluster group is the smallest
   example. Besides bob through the WAC, the helpers offer a requester with a client certificate
   (`harness.UserConfig`), bob impersonating himself with extras or warrants of his choice
   (`selfImpersonating`, `impersonating`), and a tree spread over two shards (`twoShardSpec`), for
   the question of who can give themselves the new identity.
4. Run `task test-e2e-stock` and `task test-e2e-fork` and commit both results pages.
