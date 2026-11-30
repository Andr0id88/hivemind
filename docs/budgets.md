# Weekly repository budgets

Add one token or USD limit per repository in your local `config.toml`:

```toml
[budgets]
"/home/user/projects/app" = { tokens = 2000000 }
"/home/user/projects/library" = { usd = 25.0 }
```

Use clean absolute paths and exactly one positive limit. Hivemind reads this
table and never rewrites it. Limits are informational: reaching one does not
stop, pause or change an agent.

Analytics shows configured repositories for the current Monday-to-Monday
calendar week in local time, independently of its 7/30-day report selector.
Repositories without a budget retain their existing analytics display.
Overview shows a warning when a limit is reached or the recorded pace is
projected to reach it before the next Monday. Invalid configuration or a failed
read appears as an error, with a retry action.

Tokens include input, output and cache writes, excluding cache reads. USD means
the supported Claude API-equivalent subtotal at the app's dated price table,
not a subscription bill. Codex, Copilot and unknown Claude models remain
unpriced. When these calls are present, the UI explicitly says the total cost
and pace may be higher; no price is invented.

Usage under a configured directory belongs to that repository. The longest
configured path wins when repositories are nested, so usage is not counted
twice. Recorded task worktrees map back to their repository. Selecting a
subdirectory shows its repository's complete weekly budget, not a smaller
subdirectory allowance.

The bar tick marks elapsed calendar time. Forecasts reuse the quota-card
least-squares calculation, with hourly cumulative observations from the first
indexed call through the present. There must be at least 8.4 hours of history
and a positive trend before a seven-day forecast is shown. Inactivity is
included. No activity is assumed before the first indexed call. Forecasts are
estimates based on local usage records, not account-wide billing; missing or
unindexed sessions can understate both usage and pace.

No limits are configured by default. To remove a budget, remove its line from
the configuration and revisit Analytics or wait for the next Overview refresh.
