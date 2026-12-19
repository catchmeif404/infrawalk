# Connect AWS

Use a [read-only profile](../aws/README.md). Run these commands outside the source checkout. Replace the profile and region.

```bash
infrawalk init my-map
cd my-map
infrawalk connect aws --profile my-readonly --region ap-northeast-2
infrawalk sync
infrawalk serve
```

## Verify the snapshot

Check the account and region under `observed/`. If a collector reports incomplete coverage, inspect the skipped operations before interpreting a missing service.

## After a deployment

Run `infrawalk plan --refresh` to preview changes. Run `infrawalk sync` to replace the snapshot. See [connection accuracy](../aws/README.md#keeping-connections-accurate) and [exit codes](drift.md).
