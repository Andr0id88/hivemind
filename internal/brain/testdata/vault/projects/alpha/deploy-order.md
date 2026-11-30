---
name: deploy-order
description: Always deploy the hub before the agents
metadata:
  type: feedback
---

Deploy the hub first. See [[cache-rules]] and [[missing-note]].
The release script is `scripts/release.sh` and `scripts/old-release.sh`.

**Why:** a newer agent 400s against an old hub.
