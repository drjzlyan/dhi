package clirun

import "strings"

// Failure names why a CLI run failed (F-065), so the runtime can react to
// the cause instead of resending the same prompt blind.
type Failure string

// Failure classes.
const (
	FailAuth      Failure = "auth"       // not logged in / bad key: retrying cannot help
	FailRateLimit Failure = "rate_limit" // 429 / overloaded / usage limit: back off longer
	FailOverflow  Failure = "overflow"   // prompt or context too long: retry compacted
	FailTimeout   Failure = "timeout"    // the turn's deadline is spent
	FailStopped   Failure = "stopped"    // someone stopped the turn (ctrl+x, a reassigned card)
	FailGuard     Failure = "guard"      // DHI stopped the run: repeated tool call or spend cap (G-C4)
	FailNoFinal   Failure = "no_final"   // the stream ended without a terminal line
	FailStall     Failure = "stall"      // the watchdog killed a silent spawn (F-067)
	FailCrash     Failure = "crash"      // anything else

	// G-C5 (ADR-0048): two causes that matter to engine failover.
	FailNotInstalled Failure = "not_installed" // the CLI binary is not on PATH
	FailUnavailable  Failure = "unavailable"   // the vendor's service is down (5xx)
)

// Retryable reports whether another attempt can change the outcome.
func (f Failure) Retryable() bool {
	return f != FailAuth && f != FailTimeout && f != FailStopped && f != FailGuard && f != FailNotInstalled
}

// Failover reports whether f is in the closed set of causes a run may
// move to the agent's fallback engine for (ADR-0048): signed out, a quota
// or rate limit, not installed, service unavailable. Everything else (a
// crash, a stall, a bad prompt, a stop) stays the agent's own failure, so
// the list never grows by accident.
func (f Failure) Failover() bool {
	switch f {
	case FailAuth, FailRateLimit, FailNotInstalled, FailUnavailable:
		return true
	}
	return false
}

// GuardPrefix starts the run error of a run DHI itself stopped (G-C4);
// the reason follows. A retry would repeat the loop or the spend.
const GuardPrefix = "stopped by DHI: "

// NoStatePhrase is in the run error of a CLI that was never run here, so
// its sandbox has no folder to bind (F-113). Only the user can fix that.
const NoStatePhrase = "no state folder yet"

// failurePatterns are matched lower-cased against the run error and the
// stream's error lines, first class wins. Order matters: overflow text
// ("too long") must not be mistaken for anything else, and auth beats a
// generic rate phrase.
var failurePatterns = []struct {
	class Failure
	subs  []string
}{
	{FailGuard, []string{strings.ToLower(GuardPrefix)}},
	{FailStall, []string{"stalled: no output for"}},
	{FailNotInstalled, []string{"executable file not found", "not found on path"}},
	{FailOverflow, []string{
		"prompt is too long", "context window", "context length", "maximum context",
		"too many tokens", "argv budget",
	}},
	{FailAuth, []string{
		"invalid api key", "/login", "not logged in", "unauthorized", " 401",
		"authentication", "codex login", "please log in", NoStatePhrase,
	}},
	{FailRateLimit, []string{
		" 429", "rate limit", "rate_limit", "overloaded", " 529", "usage limit",
		"too many requests",
	}},
	{FailUnavailable, []string{
		" 503", " 502", "service unavailable", "temporarily unavailable", "bad gateway",
	}},
}

// Classify names the failure of one run from its timeout flag and its
// error text — the adapter's Finalize reason or the CLI's stderr tail.
// Stream error lines are deliberately ignored: they are mostly the
// agent's own failed tool commands (a `git push` printing "Authentication
// failed", test output mentioning 429), which say nothing about the CLI.
func Classify(timedOut bool, errText string) Failure {
	if strings.Contains(errText, "context canceled") { // a stop, not a deadline
		return FailStopped
	}
	if timedOut {
		return FailTimeout
	}
	hay := " " + strings.ToLower(errText)
	for _, p := range failurePatterns {
		for _, s := range p.subs {
			if strings.Contains(hay, s) {
				return p.class
			}
		}
	}
	if strings.Contains(hay, "without a final event") {
		return FailNoFinal
	}
	return FailCrash
}
