// @file fake.go
// @description A fake Compass for tests: health, capabilities and text tasks of compass/docs/api.md, with each task's
// answer given by the test (an output, or an error status). Calls are counted per task, their inputs and priorities
// kept, and their order.
// Used by: internal/compass and internal/mail tests.
package compasstest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	kitfake "github.com/jessevl/frameer/go/compass/compasstest"
)

// Answer is what a task answers: an output (Status 0 or 200), or an error status and code (with a Retry-After in
// seconds when RetryAfter is set).
type Answer struct {
	Status     int
	Code       string
	Output     any
	RetryAfter int
}

// Fake is a running fake Compass.
type Fake struct {
	*kitfake.Server
	Token string

	mu      sync.Mutex
	tasks   map[string]func(input json.RawMessage) Answer
	calls   map[string]int
	inputs  map[string][]json.RawMessage
	prios   map[string][]string
	order   []string // every task call, in the order they came
	model   string
	without map[string]bool
}

// New starts a fake Compass that accepts token and offers every Harbour task; Answer sets what a task says.
func New(token string) *Fake {
	f := &Fake{Token: token, tasks: map[string]func(json.RawMessage) Answer{}, calls: map[string]int{}, inputs: map[string][]json.RawMessage{}, prios: map[string][]string{}, model: "Fake-4B", without: map[string]bool{}}
	f.Server = kitfake.New(kitfake.Options{Token: token, BusyRetryAfter: "30", Handler: http.HandlerFunc(f.serve)})
	return f
}

// Answer sets a task's answer.
func (f *Fake) Answer(task string, fn func(input json.RawMessage) Answer) {
	f.mu.Lock()
	f.tasks[task] = fn
	f.mu.Unlock()
}

// Down makes every call but health answer 503 busy (or work again).
func (f *Fake) Down(down bool) {
	f.SetDown(down)
}

// Without leaves a task out of the capabilities.
func (f *Fake) Without(task string) {
	f.mu.Lock()
	f.without[task] = true
	f.mu.Unlock()
}

// Calls is how often a task was asked.
func (f *Fake) Calls(task string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[task]
}

// Inputs are the inputs a task was asked with, in order.
func (f *Fake) Inputs(task string) []json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]json.RawMessage(nil), f.inputs[task]...)
}

// Priorities are the X-Priority headers a task was asked with, in order.
func (f *Fake) Priorities(task string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.prios[task]...)
}

// Order lists every task call so far, in the order they came.
func (f *Fake) Order() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.order...)
}

// harbourTasks are the tasks the fake offers: Compass's Harbour tasks.
var harbourTasks = []string{"thread_gist", "mail_line", "recipe", "quick_replies"}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v1/capabilities" {
		f.mu.Lock()
		var tasks []string
		for _, t := range harbourTasks {
			if !f.without[t] {
				tasks = append(tasks, t)
			}
		}
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"version": "0.1.0", "device": "cpu", "models": map[string]string{"text": f.model}, "tasks": tasks, "loading": []any{}})
		return
	}
	task, ok := strings.CutPrefix(r.URL.Path, "/v1/text/")
	if !ok {
		kitfake.Fail(w, http.StatusNotFound, "unknown_task")
		return
	}
	var body struct {
		Input json.RawMessage `json:"input"`
	}
	raw, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(raw, &body); err != nil {
		kitfake.Fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	f.mu.Lock()
	f.calls[task]++
	f.inputs[task] = append(f.inputs[task], body.Input)
	f.prios[task] = append(f.prios[task], r.Header.Get("X-Priority"))
	f.order = append(f.order, task)
	fn := f.tasks[task]
	f.mu.Unlock()
	if fn == nil {
		kitfake.Fail(w, http.StatusNotFound, "unknown_task")
		return
	}
	a := fn(body.Input)
	if a.Status != 0 && a.Status != http.StatusOK {
		if a.RetryAfter > 0 {
			w.Header().Set("Retry-After", fmt.Sprint(a.RetryAfter))
		}
		kitfake.Fail(w, a.Status, a.Code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"task": task, "model": f.model, "output": a.Output, "ms": 5, "cached": false})
}
