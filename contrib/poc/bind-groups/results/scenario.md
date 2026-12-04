## Stock kcp

Build: https://github.com/kcp-dev/kcp.git, commit 30160d9e9

- The org admin created the MarketplacePolicy `engineering` in `root:orgs:acme-corp`: subjects `cluster: "2lyu68gktvlkj522:*"`, `bind: allow` for the APIExport `offer` in `root:poc-provider`.
- The marketplace wrote into `root:poc-provider`: ClusterRoleBinding `marketplace:2lyu68gktvlkj522:engineering:offer` naming Group `system:cluster-subtree:2lyu68gktvlkj522`.

| bob creates an APIBinding in | expected | kcp answered |
|---|---|---|
| his account `root:orgs:acme-corp:department` | 201, Bound | 403, apibindings.apis.kcp.io "offer" is forbidden: unable to create APIBinding: no permission to bind to export root:poc-provider:offer |
| `root:orgs:acme-corp:later`, an account created after the policy | 201, Bound | 403, apibindings.apis.kcp.io "offer" is forbidden: unable to create APIBinding: no permission to bind to export root:poc-provider:offer |

## kcp with the change

Build: https://github.com/brsmnv/kcp.git at poc/cluster-subtree-groups, commit e9250340e

- The org admin created the MarketplacePolicy `engineering` in `root:orgs:acme-corp`: subjects `cluster: "316d0bjgyllelnnm:*"`, `bind: allow` for the APIExport `offer` in `root:poc-provider`.
- The marketplace wrote into `root:poc-provider`: ClusterRoleBinding `marketplace:316d0bjgyllelnnm:engineering:offer` naming Group `system:cluster-subtree:316d0bjgyllelnnm`.

| bob creates an APIBinding in | expected | kcp answered |
|---|---|---|
| his account `root:orgs:acme-corp:department` | 201, Bound | 201, Bound |
| `root:orgs:acme-corp:later`, an account created after the policy | 201, Bound | 201, Bound |
