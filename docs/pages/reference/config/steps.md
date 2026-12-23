# Steps and events

What Barn does at each step of a task, and on each event.

## `[steps]`

`<step> = <handler>` replaces that step's default. `false` means Barn's own default. A handler is always a [table](handlers.md), and `prompt` and `handoff` take a [message](handlers.md#messages) instead.

### The nine steps

| Step | When | Default |
|---|---|---|
| `intake` | `barn new` | Writes `TASK.md` from the command's text and flags |
| `queue` | `barn start`, before anything changes | Start now. A handler that exits non-zero refuses the start |
| `choose` | `barn start` without `--account` | `default_account` |
| `setup` | `barn start` | `--folder`, else the task's `folder` key, else the task folder |
| `prompt` | `barn start` | "Do the task in TASK.md at `<path>`." |
| `open` | After a launch, unless `--no-open` or `--json` | Runs the harness's attach command in this terminal |
| `handoff` | `switch`, `reopen` | The prompt, plus "Continue where the last session stopped." |
| `on_limit` | A `harness.limit` in `barn watch`, once for each task *in progress* on the limited account | Nothing |
| `finish` | `barn finish` | Nothing. A handler that exits non-zero stops the finish unless `--force` |

| Steps | Take | A list |
|---|---|---|
| `intake`, `choose`, `setup`, `on_limit` | One handler | `E005` |
| `prompt`, `handoff` | One message | `E005` |
| `queue`, `open`, `finish` | A handler, or a list of them, run in order | Yes |

After `finish`, Barn stops the session unless `--keep-session`.

There's no `options` step: `options` under `[steps]`, in the config or a recipe, is `E005`. Put a harness's arguments in `args` under `[harness.<h>]`.

## `[events]`

`"<kind>" = <handler>`, or a list `[<handler>, …]`, runs those handlers after a command's change, for every event of that kind. `"*"` gets every kind. One handler needs no list. [Events](../events.md) lists the kinds. A `task.` or `barn.` kind that isn't one of them, such as `task.finsihed`, is `E005`. Any other prefix is open, and `barn doctor` warns when no harness raises the kind.
