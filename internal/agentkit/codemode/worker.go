// Package codemode lets an agent use connected MCP servers by writing a
// short script instead of being handed every tool schema (F-193,
// ADR-0053). The script runs in a separate worker process that can only
// compute and ask; the host half (host.go) makes the calls.
package codemode

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

// workerName is the argv[0] that makes DHI's binary the script worker.
const workerName = "dhi-mcp-script"

// IsWorker reports that this process was started to run a script.
func IsWorker(argv0 string) bool { return argv0 == workerName }

// The worker's limits. scriptTime is the script's own running time: the
// clock stops while the host answers a call.
const (
	scriptTime = 5 * time.Second
	heapLimit  = 256 << 20
	outputMax  = 24 << 10 // characters of result, and of logs
	stackMax   = 2000
)

// The pipe's messages, one JSON value each.
type request struct {
	Source string   `json:"source"`
	Tools  []string `json:"tools"` // mcp__<server>__<tool>
}

type fromWorker struct {
	Call *toolCall `json:"call,omitempty"`
	Done *outcome  `json:"done,omitempty"`
}

type toolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type toolReply struct {
	Text  string `json:"text"`
	Error bool   `json:"error,omitempty"`
}

type outcome struct {
	Output string `json:"output,omitempty"` // the returned value
	Logs   string `json:"logs,omitempty"`
	Error  string `json:"error,omitempty"`
}

// prelude builds tools.<server>.<tool>(args) over the one host function.
// A result that is JSON arrives parsed; a tool's failure is thrown.
const prelude = `(function (names, host) {
  "use strict";
  const safe = s => s.replace(/[^A-Za-z0-9_$]/g, "_");
  const tools = Object.create(null);
  const add = (o, k, v) => { o[k] = v; if (!(safe(k) in o)) o[safe(k)] = v; };
  for (const full of names) {
    const rest = full.slice(5), i = rest.indexOf("__");
    const server = rest.slice(0, i), name = rest.slice(i + 2);
    if (!(server in tools)) add(tools, server, Object.create(null));
    add(tools[server], name, args => {
      const r = host(full, JSON.stringify(args === undefined ? {} : args));
      if (r.error) throw new Error(server + "." + name + ": " + r.text);
      try { return JSON.parse(r.text); } catch (_) { return r.text; }
    });
  }
  const missing = (o, what) => new Proxy(o, { get: (t, k) => {
    if (typeof k !== "string" || k in t || k === "then" || k === "toJSON") return t[k];
    throw new Error("no " + what + " " + JSON.stringify(k) + "; there are: " + Object.keys(t).slice(0, 40).join(", "));
  }});
  for (const s of Object.keys(tools)) tools[s] = missing(tools[s], "tool");
  return missing(tools, "server");
})`

// Worker runs one script read from in and writes calls and the outcome
// to out. It returns the process's exit code.
func Worker(in io.Reader, out io.Writer) int {
	debug.SetGCPercent(50)
	dec, enc := json.NewDecoder(in), json.NewEncoder(out)
	var req request
	if err := dec.Decode(&req); err != nil {
		return 2
	}
	var (
		mu      sync.Mutex // enc: the watchdog may answer for a stuck script
		waiting atomic.Bool
	)
	done := func(o outcome) {
		mu.Lock()
		_ = enc.Encode(fromWorker{Done: &o})
	}
	vm := goja.New()
	vm.SetMaxCallStackSize(stackMax)
	go watch(vm, &waiting, func() {
		done(outcome{Error: "the script used too much memory (256 MB); filter results as you read them"})
		os.Exit(0)
	})
	done(run(vm, req, func(c toolCall) (toolReply, error) {
		waiting.Store(true)
		defer waiting.Store(false)
		mu.Lock()
		err := enc.Encode(fromWorker{Call: &c})
		mu.Unlock()
		var r toolReply
		if err == nil {
			err = dec.Decode(&r)
		}
		return r, err
	}))
	return 0
}

// watch stops a script that runs too long, and the process when it grows
// too large (memory cannot be taken back from a running script).
func watch(vm *goja.Runtime, waiting *atomic.Bool, tooBig func()) {
	heap := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	const tick = 5 * time.Millisecond
	used, last := time.Duration(0), time.Now()
	for range time.Tick(tick) {
		now := time.Now()
		if !waiting.Load() {
			used += now.Sub(last)
		}
		last = now
		if used > scriptTime {
			vm.Interrupt(errTime)
			used = 0
		}
		if metrics.Read(heap); heap[0].Value.Uint64() > heapLimit {
			tooBig()
		}
	}
}

var errTime = errors.New("the script ran longer than 5 seconds of its own time (waiting for tools does not count)")

func run(vm *goja.Runtime, req request, call func(toolCall) (toolReply, error)) (o outcome) {
	var logs strings.Builder
	defer func() { o.Logs = clip(logs.String()) }()
	fail := func(err error) outcome {
		var ie *goja.InterruptedError
		var ex *goja.Exception
		switch {
		case errors.As(err, &ie):
			if e, ok := ie.Value().(error); ok {
				return outcome{Error: e.Error()}
			}
		case errors.As(err, &ex):
			return outcome{Error: ex.Error()}
		}
		return outcome{Error: err.Error()}
	}
	build, err := vm.RunString(prelude)
	if err != nil {
		return fail(err)
	}
	mk, _ := goja.AssertFunction(build)
	host := func(name, args string) map[string]any {
		r, err := call(toolCall{Name: name, Args: json.RawMessage(args)})
		if err != nil { // the host is gone: nothing more can be done
			vm.Interrupt(err)
			return map[string]any{"error": true, "text": err.Error()}
		}
		return map[string]any{"error": r.Error, "text": r.Text}
	}
	tools, err := mk(goja.Undefined(), vm.ToValue(req.Tools), vm.ToValue(host))
	if err != nil {
		return fail(err)
	}
	log := func(c goja.FunctionCall) goja.Value {
		for i, a := range c.Arguments {
			if i > 0 {
				logs.WriteByte(' ')
			}
			logs.WriteString(show(vm, a))
		}
		logs.WriteByte('\n')
		if logs.Len() > 4*outputMax {
			vm.Interrupt(errors.New("the script logged too much; return only what you need"))
		}
		return goja.Undefined()
	}
	_ = vm.Set("tools", tools)
	_ = vm.Set("console", map[string]any{"log": log, "info": log, "warn": log, "error": log})
	// The newline keeps a trailing // comment from eating the wrapper.
	v, err := vm.RunScript("script.js", "(async () => {"+req.Source+"\n})()")
	if err != nil {
		return fail(err)
	}
	p, ok := v.Export().(*goja.Promise)
	if !ok {
		return outcome{Error: "the script did not finish"}
	}
	switch p.State() { // every queued job ran before RunScript returned
	case goja.PromiseStateRejected:
		return outcome{Error: show(vm, p.Result())}
	case goja.PromiseStatePending:
		return outcome{Error: "the script waits for a promise that never settles; there are no timers here"}
	}
	if r := p.Result(); r != nil && !goja.IsUndefined(r) {
		o.Output = clip(show(vm, r))
	}
	return o
}

// show renders a value for the reader: text as it is, errors by message,
// the rest as JSON.
func show(vm *goja.Runtime, v goja.Value) string {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return "null"
	}
	if s, ok := v.Export().(string); ok {
		return s
	}
	if o, ok := v.(*goja.Object); ok {
		if o.ClassName() == "Error" {
			return o.String()
		}
		json := vm.Get("JSON").ToObject(vm)
		if f, ok := goja.AssertFunction(json.Get("stringify")); ok {
			if s, err := f(json, v, goja.Null(), vm.ToValue(1)); err == nil && !goja.IsUndefined(s) {
				return s.String()
			}
		}
	}
	return v.String()
}

func clip(s string) string {
	if len(s) <= outputMax {
		return s
	}
	return strings.ToValidUTF8(s[:outputMax], "") + "\n… cut here: the result was too long. Filter or summarize it in the script."
}
