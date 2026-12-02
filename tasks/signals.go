package tasks

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/dispatch"
)

// Event is the argument of the task signals.
type Event struct {
	// Backend is the backend that sends the signal.
	Backend Backend
	// Result is the result of the task.
	Result *Result
}

// The signals of a task run (django.tasks.signals). A backend sends
// TaskEnqueued after it queued a task, TaskStarted before a worker runs it,
// and TaskFinished after the run, with the status set.
var (
	TaskEnqueued dispatch.Signal[Event]
	TaskStarted  dispatch.Signal[Event]
	TaskFinished dispatch.Signal[Event]
)

func init() {
	TaskEnqueued.ConnectUID("tasks.log_task_enqueued", logTaskEnqueued)
	TaskStarted.ConnectUID("tasks.log_task_started", logTaskStarted)
	TaskFinished.ConnectUID("tasks.log_task_finished", logTaskFinished)
	checks.Register(checkTasks)
}

// logTaskEnqueued logs an enqueued task at the debug level.
func logTaskEnqueued(ctx context.Context, ev Event) error {
	slog.DebugContext(ctx, fmt.Sprintf("Task id=%s path=%s enqueued backend=%s",
		ev.Result.ID, ev.Result.Task.ModulePath(), ev.Result.Backend))
	return nil
}

// logTaskStarted logs a started task at the info level.
func logTaskStarted(ctx context.Context, ev Event) error {
	slog.InfoContext(ctx, taskState(ev.Result))
	return nil
}

// logTaskFinished logs a finished task: a failed one at the error level with
// its last error, a successful one at the info level.
func logTaskFinished(ctx context.Context, ev Event) error {
	r := ev.Result
	if r.Status == StatusFailed && len(r.Errors) > 0 {
		slog.ErrorContext(ctx, taskState(r), "error", r.Errors[len(r.Errors)-1].Traceback)
		return nil
	}
	level := slog.LevelInfo
	if r.Status == StatusFailed {
		level = slog.LevelError
	}
	slog.Log(ctx, level, taskState(r))
	return nil
}

// taskState is the log message of a started or finished task.
func taskState(r *Result) string {
	return fmt.Sprintf("Task id=%s path=%s state=%s", r.ID, r.Task.ModulePath(), r.Status)
}

// checkTasks runs the checks of the configured backends (Django's
// check_tasks). A backend that cannot be built is an error; Django's check
// raises InvalidTaskBackend there.
func checkTasks(*checks.Context) []checks.Message {
	var messages []checks.Message
	for _, alias := range Aliases() {
		b, err := Get(alias)
		if err != nil {
			messages = append(messages, checks.Message{Level: checks.LevelError, Msg: err.Error(), Obj: alias})
			continue
		}
		messages = append(messages, b.Check()...)
	}
	return messages
}
