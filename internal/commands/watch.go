package commands

import (
	"fmt"
	"strings"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/watch"
)

func Watch(args *Args) (int, error) {
	every := 0.0
	if args.Every != nil {
		var err error
		if every, err = config.ParseDuration(*args.Every); err != nil {
			fmt.Fprintf(args.Stderr, "barn: watch: --every: %s\n", err)
			return 2, nil
		}
	}
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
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
	type result struct {
		err      error
		panicked any
	}
	finished := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				finished <- result{panicked: r}
			}
		}()
		finished <- result{err: watch.Loop(barn, false, every, show)}
	}()
	select {
	case r := <-finished:
		if r.panicked != nil {
			panic(r.panicked)
		}
		if r.err != nil {
			return 1, r.err
		}
		return 0, nil
	case <-stop:
		return 130, nil
	}
}
