# Let recent visits influence the next journey

With the enterprise preset, a company record normally offers HR as `related` and CRM as `crm.leads`. Suppose someone follows the CRM link. With `utgard.WithAdaptiveBehavior(true)`, the next journey they start at the company entry can promote CRM to `related`.

Try this with two separate [client IDs](client-identity.md). Reopen the first client's old link and check the second client's first visit. Neither should inherit the new choice.

## How a destination wins

For each client, Utgard counts offers, successful continuation visits and visits crossing scenarios. Counts halve every five minutes and expire after 15 minutes without updates. The score is `(visited + followed) / sqrt(1 + offered)`. Three or more revisits can favor the first unvisited candidate.

Only enabled destinations declared by the entry are candidates. The preference stays with the journey. Reopening an entry normally reuses it for 15 minutes. Set `WithJourneyReuse(0)` to make a new selection on each entry visit. Other declared destinations remain available by name. Inspect `Offered`, `Related`, `Preference`, `Selection` and `Score` in [activity](../investigations.md).

For a custom rule, pass this option instead. It enables adaptation and chooses CRM whenever available.

```go
utgard.WithNavigationPolicy(func(choices []string, feedback map[string]utgard.Interest) string {
	for _, name := range choices {
		if name == "crm" {
			return name
		}
	}
	return ""
}),
```

An unknown choice, missing identity or incomplete measurement falls back to declared order. Navigation never grants access or imposes a penalty.

Exercise the local walker with `utgard simulate --adaptive --preset enterprise --steps 100 --seed demo`. It reports aggregate statistics. Inspect live events for individual choices.
