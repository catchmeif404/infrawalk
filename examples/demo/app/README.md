# Demo application (fake)

A made-up store whose infrastructure is in `examples/demo`. These files are what an AI reads to complete the
map: which queue, table and functions each part uses. Every value is a placeholder (account `111122223333`).

- `store-api/` – the ECS service `demo-api`
- `thumbs/` – a Lambda function behind API Gateway
- `infra/` – Terraform for the CDN
