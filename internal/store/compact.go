package store

import "github.com/Andr0id88/hivemind/internal/agent"

type rowKey struct{ agent, key string }

type titleKey struct {
	agent, session string
	rank           int
}

// batch is one Apply's events with what can be decided before the store
// is touched. Each table's own rule is kept: a usage row is replaced only
// by one with at least as much output, a title by the last one read, and a
// command's result lands on its row. Rows written once instead of many
// times are most of what a first scan costs: a streamed reply writes its
// usage on every line, a session its title on every turn.
type batch struct {
	events []agent.Event
	// results of commands in this batch, written with the command's row
	// instead of updating it afterwards
	results map[rowKey]agent.CommandResult
}

func compact(events []agent.Event) batch {
	usage := map[rowKey]int{}    // the usage row's winner, as an index into out
	titles := map[titleKey]int{} // the title's last, as an index into out
	commands := map[rowKey]bool{}
	for _, e := range events {
		if c, ok := e.(agent.Command); ok {
			commands[rowKey{c.Agent, c.Key}] = true
		}
	}
	b := batch{results: map[rowKey]agent.CommandResult{}}
	for _, e := range events {
		switch e := e.(type) {
		case agent.Usage:
			k := rowKey{e.Agent, e.Key}
			if i, ok := usage[k]; ok {
				if e.Output >= b.events[i].(agent.Usage).Output {
					b.events[i] = e
				}
				continue
			}
			usage[k] = len(b.events)
		case agent.Title:
			k := titleKey{e.Agent, e.Session, e.Rank}
			if i, ok := titles[k]; ok {
				b.events[i] = e
				continue
			}
			titles[k] = len(b.events)
		case agent.CommandResult:
			k := rowKey{e.Agent, e.Key}
			if commands[k] {
				b.results[k] = e
				// A failed result still goes on: it also drops the
				// write of that call, here or from an earlier read.
				if !e.Failed && !e.Blocked {
					continue
				}
			}
		}
		b.events = append(b.events, e)
	}
	return b
}
