# Check for drift

| Command | Result |
| --- | --- |
| `infrawalk validate --format json` | Check syntax, references, placement and credential patterns. Exit 0 allows warnings. |
| `infrawalk plan` | Check hand-written references against the last snapshot. |
| `infrawalk plan --refresh` | Query providers and compare with the snapshot in memory. |
| `infrawalk sync` | Save a new snapshot and validate the map. |

`plan` returns 0 for no changes, 2 for changes and 1 for a failed check. Check coverage warnings before
interpreting missing resources as deletions. The [CI example](../aws/github-actions-sync.yml) runs a scheduled
check and opens a pull request for changed snapshots.
