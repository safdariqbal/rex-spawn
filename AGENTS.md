# Instructions for agents

## Go code

- Follow [Effective Go](https://go.dev/doc/effective_go) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) when writing Go code.

## Commits

- Always commit after a change. Commit straight to `main` unless told otherwise.
- Use conventional commits.
- Write simple, brief messages that explain what was done and why. They should be human friendly and easy to understand. Do not use jargon, semicolons, em dashes, and the like.
- Include benchmarks if they are relevant. Only include ones that were already run. Do not run any for the message.
- Include references if necessary.
- Do not add a co-author.

## Code reviews

Adversarially review each change before committing it.

- Check it for correctness, performance claims, and any missing improvements that would make it better.
- Look for simplifications that result in net less code. There may be none. If so, just say so. Avoid:
  - Overly defensive validation of things that are already asserted ahead of time or that result in acceptable errors downstream.
  - Overly generalized functions and small one-time-use helpers.
  - Tests that are redundant or not valuable enough.
