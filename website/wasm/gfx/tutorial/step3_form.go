package tutorial

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

//snippet:start learn-form

// AddTaskFormProps configures the validated task creation form.
type AddTaskFormProps struct {
	OnAdd func(Task)
}

// AddTaskForm validates task title input using form.Use and submits new tasks.
var AddTaskForm = kitex.FC("AddTaskForm", func(p AddTaskFormProps) kitex.Node {
	f := form.Use(form.Options[Task]{Validate: validateTask})
	s := f.State()

	saveTask := func(v Task) error {
		v.Title = strings.TrimSpace(v.Title)
		p.OnAdd(v)
		f.Reset()
		return nil
	}

	submit := func() {
		v := f.State().Values
		f.HandleSubmit(saveTask)(map[string]any{
			"title":  v.Title,
			"urgent": v.Urgent,
		})
	}

	return gfx.View(gfx.ViewProps{},
		gfx.View.Style(learnStyles.formRow,
			gfx.TextInput(gfx.TextInputProps{
				ID:              "task-title-input",
				Name:            "title",
				AccessibleLabel: "New task title",
				Placeholder:     "New task title",
				Style:           learnStyles.input,
				Value:           s.Values.Title,
				OnChange: func(val string) {
					_ = f.SetField("title", val)
				},
				OnKeyDown: func(e *event.KeyEvent) {
					if e.MatchString("enter") {
						e.PreventDefault()
						submit()
					}
				},
			}),
			gfx.Label.Style(learnStyles.checkboxLabel,
				gfx.Checkbox(gfx.CheckboxProps{
					ID:      "task-urgent-checkbox",
					Name:    "urgent",
					Checked: s.Values.Urgent,
					OnChange: func(checked bool) {
						_ = f.SetField("urgent", checked)
					},
				}),
				kitex.Text("Urgent"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "task-add-btn",
				Style:   learnStyles.primaryBtn,
				OnPress: submit,
			}, kitex.Text("Add")),
		),
		kitex.If(s.Errors["title"] != "", func() kitex.Node {
			return gfx.View(gfx.ViewProps{
				ID:    "task-form-error",
				Role:  "alert",
				Style: learnStyles.errorText,
			}, kitex.Text(s.Errors["title"]))
		}),
	)
})

//snippet:end

// LearnFormDemo renders Step 3: validated task creation form plus interactive list.
var LearnFormDemo = kitex.FC("LearnFormDemo", func(_ kitex.NoProps) kitex.Node {
	tasks, setTasks := kitex.UseState(defaultTasks())
	nextID, setNextID := kitex.UseState(4)

	openCount, doneCount := tasks().Counts()

	return learnShell(
		"form-summary",
		fmt.Sprintf("%d open · %d done", openCount, doneCount),
		learnStyles.badgeMuted,
		AddTaskForm.Props(AddTaskFormProps{
			OnAdd: func(item Task) {
				id := nextID()
				setNextID(id + 1)
				item.ID = id
				setTasks.Update(func(b TaskBoard) TaskBoard {
					return append(slices.Clone(b), item)
				})
			},
		}),
		gfx.View(gfx.ViewProps{ID: "form-task-list", Style: learnStyles.scrollList},
			kitex.Map([]Task(tasks()), func(item Task, _ int) kitex.Node {
				return TaskRow.Props(TaskRowProps{
					Key:  strconv.Itoa(item.ID),
					Task: item,
					OnPress: func() {
						setTasks.Update(func(b TaskBoard) TaskBoard {
							return toggleTask(b, item.ID)
						})
					},
				})
			}),
		),
	)
})
