# Measure map quality

A map can be fully automated and still miss a dependency. Use **Quality** to see how the current map was built. Use **benchmark** with a separate, verified map to measure what the collector got right.

## Review a single map

Run from a checkout containing the benchmark command. No credentials are required.

```bash
go run ./cmd/infrawalk benchmark examples/demo
go run ./cmd/infrawalk serve examples/demo
```

Open **Map quality** next to the theme switch in Map. This view covers the current map, including hidden resources, even when the canvas is filtered. Return to the current map from a work space or imported snapshot to use it.

- **Resources** — 46 of the 47 demo resources came from collectors (97.9%). Naming an observed resource keeps it in the numerator. Generated display containers do not count.
- **Connections** — 15 of 21 distinct directed links were discovered automatically (71.4%). The three network permissions are counted separately. Repeated evidence for the same source, destination and connection kind counts once.
- **Review** — Check skipped reads first, then inspect manual connections, isolated resources and possible placement gaps. A resource can be isolated by design. The demo includes one simulated Cloudflare permission warning.

These are proportions of what is in the map. They cannot tell you how much of the real system is missing.

## Compare against a reference

The two maps below are fictional. They deliberately include a stale service, a misplaced cache and incorrect or missing links. Run from the repository root.

```bash
go run ./cmd/infrawalk benchmark examples/benchmark/candidate --reference examples/benchmark/reference
```

The candidate has a hand-written correction for the cache and a manual worker-to-database link. Both improve the visible map. Grading rebuilds the prediction from the observed blocks alone, then compares it with the complete reference. It reads local files without syncing, executing plugins or sending either map anywhere.

| Metric | What is counted | Example |
| --- | --- | --- |
| Resource coverage | Matched resources / reference resources | 11/13 = 84.6% |
| Connection precision | Correct predictions / all predictions | 7/9 = 77.8% |
| Connection recall | Correct predictions / all reference links | 7/8 = 87.5% |
| Connection F1 | 2 × TP / (2 × TP + FP + FN) | 14/17 = 82.4% |
| Placement | Exact ancestor chains / matched resources with an expected parent | 9/10 = 90.0% |
| Impact F1 | F1 across distinct failure → dependent pairs | 26/28 = 92.9% |

Here TP means a match, FP an extra prediction and FN a missed reference. One missing resource can cause several missed links. A zero denominator produces N/A. The fixture tests the scoring rules. These numbers are not estimates of production performance.

## Prepare your own reference

1. Pick the same accounts, regions, providers and observation time for both maps. Keep real maps outside the source tree. Use a separately verified reference with stable IDs and matching resource kinds. Display titles and renamed HCL labels are not IDs. Without an ID, the comparison falls back to the local key and kind.
2. Check every link's direction and type. Include expected links the collector missed. Remove incorrect observations **from an independent reference copy**. Copying the unverified candidate as the reference can make the result look perfect. Avoid running sync in the reference directory.
3. Review source coverage. Treat missing observations as unknown until verified. A collector warning can reduce recall. A clean report cannot prove that every service was read. The missing-source estimate only detects providers with no matching observed account.
4. Save aggregate results with a build identifier, reference revision and scope. Use the same reference to compare builds.

```bash
infrawalk benchmark ./my-map --reference ./verified-map --format json > scores.json
```

JSON contains counts and ratios. For example, `accuracy.connections.precision` has `num`, `den` and a fractional `value` between 0 and 1, or a null value for an undefined ratio. Without a reference, `accuracy` is null. Keep even aggregate reports private when the inventory size is sensitive.

## What impact means

The benchmark compares reachability in two graphs. Each distinct pair of failed resource and potential dependent is counted once, including indirect dependencies. A queue can affect both producers and consumers. Network permissions, deployment, DNS and secret references are excluded from this calculation. It estimates agreement with the reference graph. Confirm real outages, retries and failover separately.

## Compare two builds

Save the first graded report outside the map. Run the second build against the same reference and scope.

```bash
infrawalk benchmark ./my-map --reference ./verified-map --format json > baseline.json
infrawalk benchmark ./my-map --reference ./verified-map --baseline baseline.json
```

Refresh the candidate with the new collector before the second measurement when testing a collector change. Rereading an old snapshot cannot recover evidence that was never saved. Deltas are percentage points. A changed reference fingerprint, a missing grade or an older report without a fingerprint cannot be compared. A fingerprint checks the reference graph, not the clocks, collection permissions or completeness of the two snapshots.

In **Map** and **World**, expand connection evidence to see the origin of the link. Explicit configuration, inferred matches, manual links and access permissions have different meanings. These labels do not claim a measured probability.
