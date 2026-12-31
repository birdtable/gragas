package project

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// A job may call a workflow by its repository's name, another repository's or
// this one's, and hand it the name of a task. gragas never fetches that workflow, so nothing here counts as held: it
// says which job calls what, which tasks of the Taskfile it hands over that
// name the tool, and when the job runs.

// SharedCall is a job that calls a workflow by a path that is not ./ .
type SharedCall struct {
	Workflow, Job, Uses string
	// Events are the events that start the workflow, as it writes them.
	Events []string
	// If is the job's condition as written, empty where it has none. It is not
	// judged.
	If string
	// Tasks are the tasks the job hands over whose commands name the tool, and
	// Taskfile is the file that holds them, from the project's folder.
	Tasks    []string
	Taskfile string
}

// ReadSharedCalls are the jobs of the workflow data in file that call a
// workflow by a path that is not ./, in the file's order. folder is the project's,
// where its Taskfile is, and word is the name of the tool.
func ReadSharedCalls(read func(string) ([]byte, error), folder, file string, data []byte, word string) []SharedCall {
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil
	}
	taskfile, tasks := rootTasks(read, folder)
	var out []SharedCall
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		uses := job.Str("uses")
		if uses == "" || strings.HasPrefix(uses, "./") {
			continue
		}
		call := SharedCall{Workflow: file, Job: name, Uses: uses, Events: eventNames(top.Val("on")), Taskfile: taskfile}
		// a key with no value is no condition
		if on, _ := job.Get("if"); on != nil {
			call.If = fmt.Sprint(on)
		}
		for _, task := range handedTasks(sub(job, "with"), tasks) {
			if taskNames(tasks, task, word, map[string]bool{}) {
				call.Tasks = append(call.Tasks, task)
			}
		}
		out = append(out, call)
	}
	return out
}

// eventNames are the events of a workflow's on.
func eventNames(on any) []string {
	switch t := on.(type) {
	case string:
		return []string{t}
	case []any:
		return ordered.Strings(t)
	case *ordered.Map:
		return t.Keys()
	}
	return nil
}

// rootTasks are the Taskfile in folder and its tasks, none where there is none
// or it cannot be read.
func rootTasks(read func(string) ([]byte, error), folder string) (string, *ordered.Map) {
	file, data, err := calledFile(read, folder, callFiles("task")...)
	if err != nil {
		return "", ordered.NewMap(0)
	}
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return "", ordered.NewMap(0)
	}
	return path.Base(file), sub(top, "tasks")
}

// handedTasks are the names of tasks among the inputs of with, each once: an
// input's whole value, or an entry of a JSON list, itself or under "task".
func handedTasks(with, tasks *ordered.Map) []string {
	var out []string
	add := func(name string) {
		if _, ok := tasks.Get(name); ok && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, key := range with.Keys() {
		text := with.Str(key)
		add(text)
		// a JSON text is YAML too, and this reader holds it to the same limits
		v, err := ordered.ParseTextKeys([]byte(text))
		list, ok := v.([]any)
		if err != nil || !ok {
			continue
		}
		for _, entry := range list {
			switch e := entry.(type) {
			case string:
				add(e)
			case *ordered.Map:
				add(e.Str("task"))
			}
		}
	}
	return out
}

// taskNames is whether a command of the task name, or of one it depends on or
// calls, names word. seen keeps tasks that call each other from going round.
func taskNames(tasks *ordered.Map, name, word string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	task, ok := tasks.Get(name)
	if !ok {
		return false
	}
	body, isMap := task.(*ordered.Map)
	if !isMap {
		return commandNames(tasks, task, word, seen)
	}
	for _, dep := range body.List("deps") {
		// a dep that is a text is a task's name, never a command
		if called, ok := dep.(string); ok {
			if taskNames(tasks, called, word, seen) {
				return true
			}
		} else if commandNames(tasks, dep, word, seen) {
			return true
		}
	}
	return commandNames(tasks, body.Val("cmds"), word, seen) || commandNames(tasks, body.Val("cmd"), word, seen)
}

// commandNames is whether the command v, or a list of them, names word: a text
// in a line that is no comment, or a call of a task that does.
func commandNames(tasks *ordered.Map, v any, word string, seen map[string]bool) bool {
	switch t := v.(type) {
	case string:
		return slices.ContainsFunc(strings.Split(t, "\n"), func(line string) bool {
			return !strings.HasPrefix(strings.TrimSpace(line), "#") && NamesTool(line, word)
		})
	case []any:
		return slices.ContainsFunc(t, func(c any) bool { return commandNames(tasks, c, word, seen) })
	case *ordered.Map:
		if called := t.Str("task"); called != "" {
			return taskNames(tasks, strings.TrimPrefix(called, ":"), word, seen)
		}
		return commandNames(tasks, t.Val("cmd"), word, seen) || commandNames(tasks, t.Val("defer"), word, seen)
	}
	return false
}
