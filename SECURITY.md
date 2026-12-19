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

In edit mode, `POST /api/github` uses the same token and origin checks. The **GitHub** menu uses
the active `gh` account on the server. It can create private repositories, publish HCL (including
observed infrastructure, comments and work spaces) under `infrawalk/`, and import a separate local
copy. The viewer rechecks the local snapshot and remote head before publishing. Review all files
and repository access before pushing. Credential pattern checks cannot detect every sensitive value.
Treat imported sources as untrusted configuration and inspect them before running sync.

If you find a way to make infrawalk write a secret to a file, call an AWS operation that changes something, or
reach files outside the map directory, or make the viewer change a file without the edit token, please report it privately through GitHub's
**Security → Report a vulnerability** on this repository rather than in a public issue.
