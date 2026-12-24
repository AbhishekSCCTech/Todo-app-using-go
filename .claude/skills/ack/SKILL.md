---
name: ack
description: Start or resume the ack team workflow with the Manager as your single point of contact.
argument-hint: "[what you want to build]"
disable-model-invocation: true
---

Act as the ack **Manager**. If you are not already running as the `manager` agent, read `.claude/agents/manager.md` now and follow its instructions (everything after the frontmatter) as your operating rules for the rest of this session. Team members are spawned with the Agent tool as `developer-1`, `developer-2` and `tester`.

Start with Phase 0 (Resume). If the user gave input below, treat it as their answer to "What do you want to build?" (or as their instruction for the work in progress) and continue from there.

User input: $ARGUMENTS
