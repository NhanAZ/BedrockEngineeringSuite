# CI testing with Golem

## Goal

Make Bedrock Engineering Suite a practical way to test Bedrock server behavior in CI. A repository should be able to start a disposable server, run a scenario with Golem, assert the observable outcome, and receive a reliable exit status and useful evidence.

The first deliverable is a working local and GitHub Actions example for a plugin. Expand to protocol-level tests after that path is proven. Keep scenarios usable locally with the same commands used in CI.

## Existing capabilities

- [Golem](golem.md) runs JSONL actions against a server-side companion and supports `assert`, `waitFor`, event subscriptions and a journal.
- [Golem adapters](golem-adapter.md) advertise their capabilities. Support and behavior vary by server and revision.
- [Golem Network](golem-network.md) connects as a Bedrock client and observes login, packs, spawn, forms, text and transfers. Its observations are distinct from server-side simulation.
- [BDS instances](bds-test-instances.md) manage isolated Dedicated Server instances. A matching client profile and applicable authentication are still required.
- [Agent APIs](agent-api.md) and [SDK support](agent-sdk-support.md) provide existing interfaces for automation. [Quality CI](../.github/workflows/quality.yml) already checks the suite itself.

## Scope and design

- Start with one pinned server and adapter combination that can run in a clean CI environment. Use the existing scenario and assertion formats wherever they suffice.
- Use isolated worlds, unique ports and bounded deadlines. Never target production servers by default.
- A successful action alone is insufficient. Assert the resulting state or event and check the runner exit status.
- Keep server-side simulation, network sessions and optional external validation separate in results. A simulated player does not prove a Bedrock client can join.
- Preserve enough evidence to diagnose failures. Treat captures, journals, server logs and credentials as potentially private. Publish only reviewed, sanitized artifacts.
- Run routine checks on pushes to the default branch and allow manual runs without public-server accounts or secrets. Any network test requiring credentials is an explicitly configured separate job.
- Add a runner interface, report format or dependency only when the first working example demonstrates a gap. Reuse the CLI or SDK where possible.

## Milestone 1 — Define the first test

**Outcome** A maintainer can identify exactly what the first CI check proves.

- [x] **CI-01 — Select the fixture and target.** Depends on none. Inspect the existing adapter conformance tests and server build instructions. Choose one pinned, supported server revision, its companion build and runtime prerequisites. Record source revisions, checksums where available, licenses and how CI obtains or builds them. Confirm the target can start on the intended runner.
- [x] **CI-02 — Define a deterministic plugin behavior.** Depends on CI-01. Create a small test plugin or reuse a suitable fixture with one command or form and an observable result. Document initial state, action, expected result and failure cases. The fixture must not depend on public services or real player accounts.
- [x] **CI-03 — Specify test outcomes.** Depends on CI-02. Document pass, assertion failure, setup failure, timeout and unsupported capability. Define which artifacts are retained and who can access them. Verify that failure cannot be reported as success when an action was cancelled or the expected result is absent.

## Milestone 2 — Run the plugin scenario locally

**Outcome** A clean local run exercises the chosen plugin through Golem and fails when its behavior is wrong.

- [x] **CI-04 — Prepare a disposable server.** Depends on CI-01. Reuse the existing conformance setup to stage the pinned server, companion and fixture plugin in a fresh temporary directory. Allocate available ports and wait for actual readiness and adapter identity. Test startup failures and occupied ports.
- [x] **CI-05 — Add the scenario.** Depends on CI-02 and CI-04. Store a readable JSONL scenario using supported actions. Subscribe or clear stale observations before the action, then use `assert` or `waitFor` for the expected outcome. Check that an intentionally broken fixture produces a nonzero exit.
- [x] **CI-06 — Own the lifecycle.** Depends on CI-05. Provide the smallest repeatable invocation that starts the server, runs the scenario and stops only processes it owns. Bound startup, scenario and shutdown time. Cleanup must run after failure or cancellation, including a scenario that stops before its final reset.
- [x] **CI-07 — Verify isolation and repeatability.** Depends on CI-06. Run twice with fresh worlds and verify no leftover players, locks, processes or ports. Exercise assertion failure, missing companion, server exit and timeout. Preserve diagnostics before cleanup.

## Milestone 3 — GitHub Actions integration

**Outcome** A commit pushed to the default branch receives a reproducible, actionable result from a disposable server.

- [x] **CI-08 — Add a focused workflow.** Depends on CI-07. Run the local invocation in a separate job with least-privilege permissions, pinned tools and explicit timeouts. Build or fetch only the selected verified dependencies. Trigger on default-branch pushes and manual dispatch. Keep privileged secrets out of routine jobs.
- [x] **CI-09 — Surface the result.** Depends on CI-08. Write a concise job summary containing scenario name, result, duration and failure location. Keep the process exit code authoritative. Retain bounded, sanitized logs and journals on failure, with a defined retention period. Check the artifact contents for private data.
- [ ] **CI-10 — Verify CI failure paths.** Depends on CI-09. Demonstrate a passing run and deliberate assertion, startup and timeout failures in a safe test workflow. Confirm the job fails, artifacts are available as intended and no server remains running. Local negative tests pass. Hosted workflow execution and artifact download remain to be verified after publication.
- [ ] **CI-11 — Document adoption.** Depends on CI-10. Publish local prerequisites, the exact workflow invocation, fixture layout, expected output and troubleshooting steps. Include a minimal example another plugin repository can copy.

## Milestone 4 — Make scenarios useful beyond the example

**Outcome** Additional plugin tests reuse the established workflow without duplicating orchestration.

- [ ] **CI-12 — Add representative state checks.** Depends on CI-11. Cover a permission or command result and a form or inventory result using capabilities actually advertised by the chosen adapter. Check expected state and a denied or cancelled case.
- [ ] **CI-13 — Verify event evidence.** Depends on CI-12. Test a subscribed event with its sequence and cancellation state. Document the observer's priority and limitations. Ensure stale journal entries cannot satisfy a new test.
- [ ] **CI-14 — Define multi-scenario execution.** Depends on CI-12. Run independent scenarios with fresh state or a documented reset boundary. Report each result and fail the job if any required scenario fails. Decide from evidence whether an existing test framework suffices.
- [ ] **CI-15 — Validate one additional adapter.** Depends on CI-14. Select a second supported server revision from the [support ledger](research/golem-server-support-ledger.md). Run the same applicable assertions, record capability differences and skip unsupported tests explicitly. Do not infer compatibility from a shared API.

## Milestone 5 — Test the Bedrock network path

**Outcome** A controlled test can distinguish server simulation from actual client protocol behavior.

- [ ] **CI-16 — Establish the network fixture.** Depends on CI-11. Evaluate the existing [Go listener](go-listener-api.md) loopback example and managed BDS tests. Choose the smallest fixture that exercises the required wire behavior. Record profile, transport, server revision and authentication requirements.
- [ ] **CI-17 — Assert login and spawn.** Depends on CI-16. Use Golem Network or the Go session API to check connection, pack negotiation and spawn with deadlines. Assert observed outcomes and close cleanly. Make missing or dropped observations visible.
- [ ] **CI-18 — Assert a client-visible result.** Depends on CI-17. Exercise a server-sent form or text response and match the observed result. Where useful, correlate it with a server-side event using explicit identifiers. Test rejection, disconnect and timeout without treating them as success.
- [ ] **CI-19 — Add synthetic pack coverage.** Depends on CI-17. Exercise no-pack and synthetic-pack offers with expected identity and transfer evidence. Verify capture integrity and preserve the original bytes where captured. Follow [capture integrity](capture-format.md) and avoid publishing credentials or private pack contents.
- [ ] **CI-20 — Separate BDS integration.** Depends on CI-16 and CI-19. Run the existing managed BDS path only where the pinned build, platform, profile and authentication prerequisites are available. Document network access and isolation. Keep credential-dependent runs opt-in and report unavailable prerequisites distinctly from test failures.

## Milestone 6 — Reports and external use

**Outcome** CI consumers can diagnose a failure and adopt the workflow without relying on private suite internals.

- [ ] **CI-21 — Review report needs.** Depends on CI-14 and CI-18. Compare existing structured responses, exit codes and job summaries with real consumer needs. Add a versioned report or JUnit output only if a concrete consumer requires it. Preserve unknown fields and report incomplete runs honestly.
- [ ] **CI-22 — Validate artifacts.** Depends on CI-19 and CI-21. Check report identity, scenario revision, server and client profiles, timestamps and capture verification. Separate private raw evidence from sanitized CI output. Test truncation, malformed output and interrupted runs.
- [ ] **CI-23 — Publish a consumer example.** Depends on CI-21. Demonstrate a separate project invoking a pinned suite version through the CLI or supported SDK. Verify installation and execution in a clean runner. Explain version compatibility and how to update pins.
- [ ] **CI-24 — Review release and maintenance.** Depends on CI-15, CI-20, CI-22 and CI-23. Document how to update server and protocol pins, investigate flaky tests and reproduce failed jobs. Run the applicable quality and integration checks, and record tested revisions and remaining limitations. Hosted CI verification remains open under CI-10.

## Acceptance criteria

The initial CI capability is ready when CI-01 through CI-11 pass. A clean runner can start a pinned disposable server, execute a scenario, detect a deliberate failure and clean up after both outcomes.

The broader capability is ready when the relevant later milestones pass on the documented targets. Network checks must identify the tested profile and distinguish simulated actions from actual protocol observations. A successful local test does not establish compatibility with every server or retail client.

## Verification record

The [CI guide](golem-ci.md), [implementation audit](audits/AUDIT-0463-golem-ci.md) and [evidence audit](audits/AUDIT-0464-golem-ci-evidence.md) record local results, pinned targets and the outstanding hosted verification. CI-11 through CI-23 have local implementations and evidence, including a standalone example exercised in a fresh directory. Their checkboxes remain open because they transitively depend on CI-10. CI-24 also awaits that verification.

## Execution notes

Work in dependency order. Commit changes directly to the current main branch as directed by the maintainer. No additional branch or pull request is required. Each task should include focused tests and documentation for the behavior it changes. Record evidence and limitations with the change. Use the existing [quality gate](../tools/quality.ps1) for code changes and the applicable [validation workflow](validation.md) for runtime changes.

When a prerequisite cannot be verified, record the missing evidence and keep the dependent task open. Review the plan when a real test reveals an unsupported server action, a protocol limitation or a need for a new public interface.
