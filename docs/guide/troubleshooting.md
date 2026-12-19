# Troubleshooting

| Symptom | What to check |
| --- | --- |
| Edit mode will not open | Use the full URL from the current server run, including the token. A new tab needs its own copy of the URL. |
| The map shows “incomplete” | Check the skipped source and its permissions. The demo deliberately includes one such warning. |
| CLI and viewer counts differ | CLI counts include containers. The map counts visible resource types, groups subnets as spaces and hides DNS records by default. |
| A DB line is missing | Check **Network access** and [endpoint configuration](../aws/README.md#keeping-connections-accurate). Add a verified link if the collector cannot see it. |
| GitHub changes appeared during review | Fetch the latest copy, reconcile your edits and review again. |

## Isolate the failure

```bash
infrawalk --version
infrawalk validate
infrawalk plugins
infrawalk plan
```

Fix validation errors first. If a plugin is missing, check its executable in `PATH`. If the snapshot is old, [preview a refresh](drift.md). Reproduce issues with fictional data before posting logs or screenshots.
