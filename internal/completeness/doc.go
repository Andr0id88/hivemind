// Package completeness holds the test that every registered agent either
// implements each generic capability or declares, with a reason, that it
// cannot (see agent.Unsupported). It lives apart from internal/agent
// because its probes import the packages that import agent.
package completeness
