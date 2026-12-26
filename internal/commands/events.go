package commands

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/events"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

// interrupted returns a channel closed on Ctrl-C, and a function that stops watching; tests replace it.
var interrupted = func() (<-chan struct{}, func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	done := make(chan struct{})
	stop := make(chan struct{})
	go func() {
		select {
		case <-signals:
			close(done)
		case <-stop:
		}
	}()
	return done, func() { signal.Stop(signals); close(stop) }
}

// followPoll is how often --follow looks for new events.
var followPoll = 500 * time.Millisecond

// eventRow is an event's columns in barn events: when, kind, task, account and summary.
func eventRow(event model.Event) []string {
	return []string{event.At.Format("2006-01-02 15:04"), event.Kind, event.Task, event.Account, eventSummary(event)}
}

func eventSummary(event model.Event) string {
	data := event.Data
	if data == nil {
		data = model.NewDict()
	}
	switch event.Kind {
	case "harness.limit":
		window, isText := data.Get("window").(string)
		if used, ok := eventNumber(data.Get("used_percent")); isText && window != "" && ok {
			return fmt.Sprintf("%s %.0f%%", window, math.Floor(used))
		}
	case "task.switched":
		// The account column already has the new account.
		if data.Has("from") {
			from := eventValue(data.Get("from"), "")
			if from == "" {
				return ""
			}
			return "from " + from
		}
	}
	parts := make([]string, 0, data.Len())
	for _, item := range data.Items() {
		parts = append(parts, model.PyStr(item.Key)+"="+eventValue(item.Value, "null"))
	}
	return strings.Join(parts, " ")
}

func eventNumber(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}

// eventValue is a data value as Go writes it, a path under home with ~, none as null.
func eventValue(v any, none string) string {
	switch v := v.(type) {
	case nil:
		return none
	case string:
		if strings.HasPrefix(v, "/") {
			if short := render.Tilde(v); strings.HasPrefix(short, "~") {
				return short
			}
		}
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case []any, *model.Dict:
		return model.Dumps(v)
	}
	return model.PyStr(v)
}

// eventText is the events as aligned columns, one line per event; "" when there are none.
func eventText(events []model.Event) string {
	if len(events) == 0 {
		return ""
	}
	rows := make([][]string, len(events))
	for i, e := range events {
		rows[i] = eventRow(e)
	}
	// The log has no header line, so the first event takes its place.
	return render.Table(rows[0], rows[1:])
}

// eventTask is the task --task names: a current task's exact name, else an exact name in the log, such as a
// removed task's, else the current task name is a unique prefix of; E002 when it's a prefix of several. A
// name that matches none of these is used as it is.
func eventTask(b *app.Barn, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	task, findErr := b.Store.Find(name)
	if findErr == nil && task.Name == name {
		return name, nil
	}
	one := 1
	logged, err := b.Log.Read(&one, "", name)
	if err != nil {
		return "", err
	}
	if len(logged) > 0 {
		return name, nil
	}
	var e *errs.Error
	if errors.As(findErr, &e) && e.Code == "E001" {
		return name, nil
	}
	if findErr != nil {
		return "", findErr
	}
	return task.Name, nil
}

// defaultTail is how many events barn events prints without --tail, --since or --until.
const defaultTail = 20

// pickedEvents are the events --tail, --since and --until pick: at or after --since and before --until, and of
// those the last --tail.
func pickedEvents(log *events.EventLog, args *Args, task string) ([]model.Event, error) {
	if args.Since.IsZero() && args.Until.IsZero() {
		n := defaultTail
		if args.Tail != nil {
			n = *args.Tail
		}
		return log.Read(&n, args.Kind, task)
	}
	all, err := log.Read(nil, args.Kind, task)
	if err != nil {
		return nil, err
	}
	var found []model.Event
	for _, e := range all {
		if !e.At.Before(args.Since) && (args.Until.IsZero() || e.At.Before(args.Until)) {
			found = append(found, e)
		}
	}
	if args.Tail != nil && len(found) > *args.Tail {
		found = found[len(found)-*args.Tail:]
	}
	return found, nil
}

func Events(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	name, err := eventTask(barn, args.Task)
	if err != nil {
		return 1, err
	}
	log := barn.Log
	found, err := pickedEvents(log, args, name)
	if err != nil {
		return 1, err
	}
	if !args.Follow {
		items := []any{}
		for _, e := range found {
			items = append(items, e.ToDict())
		}
		text := eventText(found)
		if text == "" {
			text = "No events."
		}
		return Reply(args, model.NewDict("events", items), text), nil
	}
	show := func(e model.Event) {
		if args.JSON {
			fmt.Fprintln(args.Stdout, model.Dumps(e.ToDict()))
		} else {
			fmt.Fprintln(args.Stdout, eventText([]model.Event{e}))
		}
	}
	if args.JSON {
		for _, e := range found {
			show(e)
		}
	} else if len(found) > 0 {
		fmt.Fprintln(args.Stdout, eventText(found))
	}
	stop, done := interrupted()
	defer done()
	fresh := make(chan model.Event)
	quit := make(chan struct{})
	defer close(quit)
	go func() {
		for e := range log.Follow(args.Kind, name, followPoll) {
			select {
			case fresh <- e:
			case <-quit:
				return
			}
		}
	}()
	for {
		select {
		case e := <-fresh:
			show(e)
		case <-stop:
			return 130, nil
		}
	}
}
