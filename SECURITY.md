# Security

infrawalk reads cloud accounts, so it is built to hold names only: secret values are rejected by `validate`,
`sync` and the MCP edit tools, and the AWS collector can only call `Describe*`, `List*` and `Get*` operations
(enforced by tests).

If you find a way to make infrawalk write a secret to a file, call an AWS operation that changes something, or
reach files outside the map directory, please report it privately through GitHub's
**Security → Report a vulnerability** on this repository rather than in a public issue.
