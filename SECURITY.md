# Security

infrawalk reads cloud accounts, so it is built to hold names only: secret values are rejected by `validate`,
`sync` and the MCP edit tools, and the AWS collector can only call `Describe*`, `List*` and `Get*` operations
(enforced by tests).

`infrawalk serve` is read-only by default. With `--edit` it accepts `POST /api/edit`, which changes hand-written
`*.iw` files only (never observed files, never the cloud) through the same checks as the MCP tools. Edit mode starts
only on a loopback address; every request needs the random token printed at start (`X-Infrawalk-Token`), a loopback
`Host`, the page's own `Origin`, a JSON body under 64 KB, and the version of the files the page showed. On a loopback
address the server also refuses other `Host` headers for reads, so another site cannot read the map through DNS
rebinding.

If you find a way to make infrawalk write a secret to a file, call an AWS operation that changes something, or
reach files outside the map directory, or make the viewer change a file without the edit token, please report it privately through GitHub's
**Security → Report a vulnerability** on this repository rather than in a public issue.
