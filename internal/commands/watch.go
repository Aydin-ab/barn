package commands

import (
	"fmt"
	"strings"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/watch"
)

func Watch(args *Args) (int, error) {
	interval := 0.0
	if args.Interval != nil {
		var err error
		if interval, err = config.ParseDuration(*args.Interval); err != nil {
			fmt.Fprintf(args.Stderr, "barn: watch: --interval: %s\n", err)
			return 2, nil
		}
	}
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	background := watch.InBackground(barn)
	lock, err := watch.Acquire(barn, background)
	if err != nil {
		return 1, err
	}
	defer func() { lock.Release() }()
	if args.Once {
		found, err := watch.Poll(barn)
		if err != nil {
			return 1, err
		}
		items := []any{}
		var lines []string
		for _, e := range found {
			items = append(items, e.ToDict())
			lines = append(lines, watch.Line(e))
		}
		text := strings.Join(lines, "\n")
		if text == "" {
			text = "No new events."
		}
		return Reply(args, model.NewDict("events", items), text), nil
	}
	show := func(e model.Event) {
		if args.JSON {
			fmt.Fprintln(args.Stdout, model.Dumps(e.ToDict()))
		} else {
			fmt.Fprintln(args.Stdout, watch.Line(e))
		}
	}
	stop, done := interrupted()
	defer done()
	for {
		select {
		case r := <-loop(barn, interval, show, lock):
			if r.panicked != nil {
				panic(r.panicked)
			}
			if r.err != nil {
				return 1, r.err
			}
		case <-stop:
			return 130, nil
		}
		// A command that put a task in progress since the last pass found the lock held and started no watcher. One
		// that does so from here on finds it free.
		lock.Release()
		if background {
			if need, err := watch.Needs(barn); err != nil {
				return 1, err
			} else if need == "" {
				fmt.Fprintln(args.Stdout, "No task in progress needs barn watch, so it stopped.")
				return 0, nil
			}
		}
		if lock, err = watch.Acquire(barn, background); err != nil {
			return 1, err
		}
	}
}

type result struct {
	err      error
	panicked any
}

// loop runs watch.Loop beside the command, which can then answer a Ctrl-C, and sends how it ended.
func loop(b *app.Barn, interval float64, show func(model.Event), lock *watch.Lock) <-chan result {
	finished := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				finished <- result{panicked: r}
			}
		}()
		finished <- result{err: watch.Loop(b, false, interval, show, lock)}
	}()
	return finished
}
