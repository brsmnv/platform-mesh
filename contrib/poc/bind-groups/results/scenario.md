## Stock kcp

Build: https://github.com/kcp-dev/kcp.git, commit 30160d9e9

- The org admin created the MarketplacePolicy `engineering` in `root:orgs:acme-corp`: subjects `path: "root:orgs:acme-corp:*"`, `bind: allow` for the APIExport `offer` in `root:poc-provider`.
- The marketplace wrote into `root:poc-provider`: ClusterRoleBinding `marketplace:34ziipjcps1hjwlj:engineering:offer` naming Group `system:kcp:binding:path:root:orgs:acme-corp`.

| bob creates an APIBinding in | expected | kcp answered |
|---|---|---|
| his account `root:orgs:acme-corp:department` | 201, Bound | 403, apibindings.apis.kcp.io "offer" is forbidden: unable to create APIBinding: no permission to bind to export root:poc-provider:offer |
| `root:orgs:acme-corp:later`, an account created after the policy | 201, Bound | 403, apibindings.apis.kcp.io "offer" is forbidden: unable to create APIBinding: no permission to bind to export root:poc-provider:offer |

## kcp with the change

Build: https://github.com/brsmnv/kcp.git at poc/apibinding-path-groups, commit c3d8575d6

- The org admin created the MarketplacePolicy `engineering` in `root:orgs:acme-corp`: subjects `path: "root:orgs:acme-corp:*"`, `bind: allow` for the APIExport `offer` in `root:poc-provider`.
- The marketplace wrote into `root:poc-provider`: ClusterRoleBinding `marketplace:yaffod7cr3g17q4e:engineering:offer` naming Group `system:kcp:binding:path:root:orgs:acme-corp`.

| bob creates an APIBinding in | expected | kcp answered |
|---|---|---|
| his account `root:orgs:acme-corp:department` | 201, Bound | 201, Bound |
| `root:orgs:acme-corp:later`, an account created after the policy | 201, Bound | 201, Bound |
