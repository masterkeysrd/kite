package tutorial

import (
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// Task represents a single item on the Task Manager board.
type Task struct {
	ID     int
	Title  string `form:"title"`
	Urgent bool   `form:"urgent"`
	Done   bool   `form:"-"`
}

// TaskBoard is an immutable-by-convention slice of tasks.
type TaskBoard []Task

func defaultTasks() TaskBoard {
	return TaskBoard{
		{ID: 1, Title: "Learn Kite"},
		{ID: 2, Title: "Ship the guide", Urgent: true},
		{ID: 3, Title: "Review notes", Done: true},
	}
}

// Counts returns the number of open and completed tasks.
func (b TaskBoard) Counts() (open, done int) {
	for _, item := range b {
		if item.Done {
			done++
		} else {
			open++
		}
	}
	return open, done
}

// ByID returns the task with the given ID, if present.
func (b TaskBoard) ByID(id int) (Task, bool) {
	for _, item := range b {
		if item.ID == id {
			return item, true
		}
	}
	return Task{}, false
}

// Toggle flips the Done flag of the task matching id.
func (b *TaskBoard) Toggle(id int) {
	*b = toggleTask(*b, id)
}

func toggleTask(b TaskBoard, id int) TaskBoard {
	next := slices.Clone(b)
	for i := range next {
		if next[i].ID == id {
			next[i].Done = !next[i].Done
			break
		}
	}
	return next
}

func filterTasks(b TaskBoard, mode string) []Task {
	if mode == "All" || mode == "" {
		return b
	}
	var out []Task
	for _, item := range b {
		if (mode == "Open" && !item.Done) || (mode == "Done" && item.Done) {
			out = append(out, item)
		}
	}
	return out
}

func validateTask(v Task) map[string]string {
	if strings.TrimSpace(v.Title) == "" {
		return map[string]string{"title": "Enter a task title first."}
	}
	return nil
}

var (
	colorPage        = style.Hex("#edf3f5")
	colorCard        = style.Hex("#ffffff")
	colorSurface     = style.Hex("#f6fafb")
	colorSurfaceEdge = style.Hex("#dce7eb")
	colorBorder      = style.Hex("#c9d9df")
	colorText        = style.Hex("#111827")
	colorMuted       = style.Hex("#486670")
	colorSubtle      = style.Hex("#7c9099")
	colorAccent      = style.Hex("#116f73")
	colorAccentHover = style.Hex("#0a5559")
	colorSoftHover   = style.Hex("#e3eef0")
	colorSuccessText = style.Hex("#0f766e")
	colorSuccessBg   = style.Hex("#e6f6f2")
	colorWarnText    = style.Hex("#b45309")
	colorWarnBg      = style.Hex("#fef3c7")
	colorErrorText   = style.Hex("#b91c1c")

	focusRing = style.S().Outline(style.Outline{
		Width:  2,
		Offset: 1,
		Color:  style.Hex("#f1ae58"),
	})
	rowHover       = style.S().Background(colorSoftHover).Border(style.BorderRounded(1, colorBorder, 8))
	primaryHover   = style.S().Background(colorAccentHover)
	secondaryHover = style.S().Background(colorSoftHover)
	inputFocus     = style.S().Border(style.BorderRounded(1, colorAccent, 7))
)

var learnStyles = struct {
	page            style.Style
	card            style.Style
	header          style.Style
	brand           style.Style
	brandDot        style.Style
	eyebrow         style.Style
	badgeMuted      style.Style
	badgeSuccess    style.Style
	badgeWarn       style.Style
	badgeAccent     style.Style
	subtitle        style.Style
	filterRow       style.Style
	filterBtn       style.Style
	filterBtnActive style.Style
	list            style.Style
	scrollList      style.Style
	rowStatic       style.Style
	rowButton       style.Style
	rowLeft         style.Style
	rowBadges       style.Style
	check           style.Style
	checkDone       style.Style
	checkMark       style.Style
	rowTitle        style.Style
	rowTitleDone    style.Style
	urgentTag       style.Style
	doneTag         style.Style
	formRow         style.Style
	input           style.Style
	checkboxLabel   style.Style
	primaryBtn      style.Style
	secondaryBtn    style.Style
	errorText       style.Style
	emptyText       style.Style
	detailTitle     style.Style
	detailMeta      style.Style
	actionRow       style.Style
}{
	page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(18).
		Background(colorPage).
		Color(colorText).
		FontSize(13),

	card: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Height(style.Percent(100)).
		Padding(18).
		Background(colorCard).
		Border(style.BorderRounded(1, colorBorder, 14)).
		BoxShadow(style.BoxShadow{
			OffsetY: 4,
			Blur:    12,
			Color:   style.RGBA(23, 52, 64, 30),
		}),

	header: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Margin(0, 0, 12, 0),

	brand: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(7),

	brandDot: style.S().
		Width(style.Px(8)).
		Height(style.Px(8)).
		Background(colorAccent).
		Border(style.BorderRounded(0, style.Transparent, 4)),

	eyebrow: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Color(colorAccent),

	badgeMuted: style.S().
		FontSize(12).
		Color(colorMuted),

	badgeSuccess: style.S().
		Padding(2, 8).
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Background(colorSuccessBg).
		Color(colorSuccessText).
		Border(style.BorderRounded(1, style.Hex("#a7ddd3"), 10)),

	badgeWarn: style.S().
		Padding(2, 8).
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Background(colorWarnBg).
		Color(colorWarnText).
		Border(style.BorderRounded(1, style.Hex("#fcd34d"), 10)),

	badgeAccent: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Color(colorAccent),

	subtitle: style.S().
		FontSize(12).
		Color(colorMuted).
		Margin(0, 0, 10, 0),

	filterRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(6).
		Margin(0, 0, 10, 0),

	filterBtn: style.S().
		Padding(4, 11).
		FontSize(12).
		Color(colorMuted).
		Background(colorSurface).
		Border(style.BorderRounded(1, colorBorder, 12)).
		Cursor(style.CursorPointer).
		Hover(&secondaryHover).
		FocusVisible(&focusRing),

	filterBtnActive: style.S().
		Padding(4, 11).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Color(style.White).
		Background(colorAccent).
		Border(style.BorderRounded(1, colorAccent, 12)).
		Cursor(style.CursorPointer).
		Hover(&primaryHover).
		FocusVisible(&focusRing),

	list: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(6),

	scrollList: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(6).
		Flex(1, 1, style.Px(0)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),

	rowStatic: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Width(style.Percent(100)).
		Padding(8, 10).
		Background(colorSurface).
		Border(style.BorderRounded(1, colorSurfaceEdge, 8)),

	rowButton: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Width(style.Percent(100)).
		TextAlign(style.TextAlignLeft).
		Padding(8, 10).
		Background(colorSurface).
		Border(style.BorderRounded(1, colorSurfaceEdge, 8)).
		Cursor(style.CursorPointer).
		Hover(&rowHover).
		FocusVisible(&focusRing),

	rowLeft: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(9),

	rowBadges: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(6),

	check: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(16)).
		Height(style.Px(16)).
		Background(style.White).
		Border(style.BorderRounded(1.5, style.Hex("#8aa3ac"), 5)),

	checkDone: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(16)).
		Height(style.Px(16)).
		Background(colorAccent).
		Border(style.BorderRounded(1.5, colorAccent, 5)),

	checkMark: style.S().
		Width(style.Px(6)).
		Height(style.Px(6)).
		Background(style.White).
		Border(style.BorderRounded(0, style.Transparent, 2)),

	rowTitle: style.S().
		FontSize(13).
		Color(colorText),

	rowTitleDone: style.S().
		FontSize(13).
		Color(colorSubtle),

	urgentTag: style.S().
		Padding(2, 7).
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Background(colorWarnBg).
		Color(colorWarnText).
		Border(style.BorderRounded(1, style.Hex("#fcd34d"), 6)),

	doneTag: style.S().
		Padding(2, 7).
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Background(colorSuccessBg).
		Color(colorSuccessText).
		Border(style.BorderRounded(1, style.Hex("#a7ddd3"), 6)),

	formRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(8).
		Margin(0, 0, 8, 0),

	input: style.S().
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		Padding(6, 9).
		FontSize(13).
		Background(style.White).
		Color(colorText).
		Border(style.BorderRounded(1, colorBorder, 7)).
		Focus(&inputFocus),

	checkboxLabel: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(5).
		FontSize(12).
		Color(colorMuted).
		Cursor(style.CursorPointer),

	primaryBtn: style.S().
		Padding(6, 12).
		FontSize(13).
		FontWeight(style.FontWeightBold).
		Background(colorAccent).
		Color(style.White).
		Border(style.BorderRounded(1, colorAccent, 7)).
		Cursor(style.CursorPointer).
		Hover(&primaryHover).
		FocusVisible(&focusRing),

	secondaryBtn: style.S().
		Padding(6, 12).
		FontSize(13).
		Background(colorSurface).
		Color(colorText).
		Border(style.BorderRounded(1, colorBorder, 7)).
		Cursor(style.CursorPointer).
		Hover(&secondaryHover).
		FocusVisible(&focusRing),

	errorText: style.S().
		FontSize(12).
		Color(colorErrorText).
		Margin(0, 0, 8, 0),

	emptyText: style.S().
		Padding(10, 4).
		FontSize(13).
		Color(colorSubtle),

	detailTitle: style.S().
		FontSize(18).
		FontWeight(style.FontWeightBold).
		Color(colorText).
		Margin(4, 0, 6, 0),

	detailMeta: style.S().
		FontSize(13).
		FontWeight(style.FontWeightBold).
		Margin(0, 0, 16, 0),

	actionRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(8),
}

func learnShell(badgeID, rightBadge string, badgeStyle style.Style, children ...kitex.Node) kitex.Node {
	header := gfx.View.Style(learnStyles.header,
		gfx.View.Style(learnStyles.brand,
			gfx.View.Style(learnStyles.brandDot),
			gfx.Text.Style(learnStyles.eyebrow, kitex.Text("TASK MANAGER")),
		),
		gfx.Text(gfx.TextProps{ID: badgeID, Style: badgeStyle}, kitex.Text(rightBadge)),
	)
	content := append([]kitex.Node{header}, children...)
	return gfx.View.Style(learnStyles.page,
		gfx.View(gfx.ViewProps{ID: "task-card", Style: learnStyles.card}, content...),
	)
}

func taskCheckIndicator(item Task) kitex.Node {
	if item.Done {
		return gfx.View.Style(learnStyles.checkDone,
			gfx.View.Style(learnStyles.checkMark),
		)
	}
	return gfx.View.Style(learnStyles.check)
}

func taskRowContent(item Task) []kitex.Node {
	titleStyle := learnStyles.rowTitle
	if item.Done {
		titleStyle = learnStyles.rowTitleDone
	}

	return []kitex.Node{
		gfx.View.Style(learnStyles.rowLeft,
			taskCheckIndicator(item),
			gfx.Text(gfx.TextProps{
				ID:    fmt.Sprintf("task-title-%d", item.ID),
				Style: titleStyle,
			}, kitex.Text(item.Title)),
		),
		gfx.View.Style(learnStyles.rowBadges,
			kitex.If(item.Urgent, func() kitex.Node {
				return gfx.View(gfx.ViewProps{
					ID:    fmt.Sprintf("task-urgent-%d", item.ID),
					Style: learnStyles.urgentTag,
				}, kitex.Text("Urgent"))
			}),
			kitex.If(item.Done, func() kitex.Node {
				return gfx.View(gfx.ViewProps{
					ID:    fmt.Sprintf("task-done-%d", item.ID),
					Style: learnStyles.doneTag,
				}, kitex.Text("Done"))
			}),
		),
	}
}

func taskRowAccessibleLabel(item Task) string {
	status := "open"
	if item.Done {
		status = "done"
	}
	if item.Urgent {
		return fmt.Sprintf("%s, urgent, %s", item.Title, status)
	}
	return fmt.Sprintf("%s, %s", item.Title, status)
}
