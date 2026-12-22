// Package board is what the dashboard shows, as data.
package board

import (
	"os"
	"sort"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
)

// Board's rows hold Go values: a time.Time or model.Date for a date, a string for a path, nil for None.
type Board struct {
	At         time.Time
	InProgress []*model.Dict
	Todo       []*model.Dict
	Done       []*model.Dict
	Accounts   []*model.Dict
}

func (b Board) ToJSON() *model.Dict {
	accts := make([]any, len(b.Accounts))
	for i, a := range b.Accounts {
		accts[i] = a
	}
	return model.NewDict(
		"at", model.IsoFormat(b.At),
		"in_progress", jsonRows(b.InProgress),
		"todo", jsonRows(b.Todo),
		"done", jsonRows(b.Done),
		"accounts", accts,
	)
}

func jsonRows(rows []*model.Dict) []any {
	out := make([]any, len(rows))
	for i, row := range rows {
		out[i] = jsonable(row)
	}
	return out
}

func jsonable(row *model.Dict) *model.Dict {
	out := model.NewDict()
	for _, item := range row.Items() {
		value := item.Value
		switch v := value.(type) {
		case time.Time:
			value = model.IsoFormat(v)
		case model.Date:
			value = v.IsoFormat()
		}
		out.Set(item.Key, value)
	}
	return out
}

func mtime(task *model.Task) time.Time {
	info, err := os.Stat(task.Path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime().Round(time.Microsecond).Local()
}

func doneSortKey(task *model.Task) time.Time {
	if !task.State.FinishedAt.IsZero() {
		return task.State.FinishedAt
	}
	return mtime(task)
}

func doneRow(task *model.Task) *model.Dict {
	var finished, estimate any
	if !task.State.FinishedAt.IsZero() {
		finished = task.State.FinishedAt
	} else {
		estimate = mtime(task)
	}
	return model.NewDict("name", task.Name, "finished_at", finished, "finished_estimate", estimate)
}

func inProgressRow(task *model.Task, now time.Time) *model.Dict {
	state := task.State
	var on, started, since, session any
	if state.On != "" {
		on = state.On
	}
	folder := state.Folder
	if folder == "" {
		folder = task.Path
	}
	if !state.StartedAt.IsZero() {
		started = state.StartedAt
		since = int(now.Sub(state.StartedAt).Seconds())
	}
	if cur := state.Current(); cur != nil {
		session = cur.ID
	}
	return model.NewDict(
		"name", task.Name,
		"account", on,
		"folder", folder,
		"started_at", started,
		"since", since,
		"session", session,
	)
}

// pyStop is where Python's done[:limit] stops: a negative limit counts from the end.
func pyStop(limit, n int) int {
	if limit < 0 {
		return max(n+limit, 0)
	}
	return min(limit, n)
}

// views is every account's view as JSON; tests replace it, as Python's monkeypatch of accounts.views.
var views = func(b *app.Barn, refresh bool) ([]*model.Dict, error) {
	found, err := accounts.Views(b, refresh, true)
	if err != nil {
		return nil, err
	}
	rows := make([]*model.Dict, len(found))
	for i, v := range found {
		rows[i] = v.ToJSON()
	}
	return rows, nil
}

func BuildBoard(b *app.Barn, refreshUsage bool) (Board, error) {
	now := clock.Now()
	st := b.Store
	board := Board{At: now, InProgress: []*model.Dict{}, Todo: []*model.Dict{}, Done: []*model.Dict{}, Accounts: []*model.Dict{}}

	running, err := st.List([]model.Status{model.InProgress})
	if err != nil {
		return board, err
	}
	sort.SliceStable(running, func(i, j int) bool {
		a, c := running[i].State.StartedAt, running[j].State.StartedAt
		if a.IsZero() != c.IsZero() {
			return !a.IsZero()
		}
		if !a.Equal(c) {
			return a.Before(c)
		}
		return running[i].Name < running[j].Name
	})
	for _, t := range running {
		board.InProgress = append(board.InProgress, inProgressRow(t, now))
	}

	todo, err := st.List([]model.Status{model.Todo})
	if err != nil {
		return board, err
	}
	for _, t := range todo {
		waiting, err := st.WaitingOn(t)
		if err != nil {
			return board, err
		}
		missing, err := st.Missing(t)
		if err != nil {
			return board, err
		}
		board.Todo = append(board.Todo, model.NewDict(
			"name", t.Name,
			"priority", t.Priority(),
			"due", t.Due(),
			"created", t.Created(),
			"waiting_on", waiting,
			"missing", missing,
		))
	}

	done, err := st.List([]model.Status{model.Done})
	if err != nil {
		return board, err
	}
	keys := make(map[*model.Task]time.Time, len(done))
	for _, t := range done {
		keys[t] = doneSortKey(t)
	}
	sort.SliceStable(done, func(i, j int) bool {
		a, c := keys[done[i]], keys[done[j]]
		if !a.Equal(c) {
			return a.After(c)
		}
		return done[i].Name < done[j].Name
	})
	for _, t := range done[:pyStop(b.Config.RecentDone, len(done))] {
		board.Done = append(board.Done, doneRow(t))
	}

	rows, err := views(b, refreshUsage)
	if err != nil {
		return board, err
	}
	board.Accounts = append(board.Accounts, rows...)
	return board, nil
}
