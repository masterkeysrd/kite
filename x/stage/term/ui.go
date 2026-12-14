package term

import (
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/x/stage"
)

type palette struct {
	canvas, sidebar, panel, field, line color.Color
	text, muted, accent, soft           color.Color
	green, amber                        color.Color
}

var (
	dark = &palette{
		canvas: style.RGB(13, 17, 24), sidebar: style.RGB(27, 35, 48),
		panel: style.RGB(39, 49, 65), field: style.RGB(60, 73, 94),
		line: style.RGB(124, 140, 163), text: style.RGB(241, 245, 249),
		muted: style.RGB(190, 202, 219), accent: style.RGB(196, 181, 253),
		soft: style.RGB(166, 174, 224), green: style.RGB(110, 231, 183),
		amber: style.RGB(251, 191, 36),
	}
	light = &palette{
		canvas: style.RGB(255, 255, 255), sidebar: style.RGB(224, 231, 240),
		panel: style.RGB(241, 245, 249), field: style.RGB(203, 215, 231),
		line: style.RGB(109, 125, 146), text: style.RGB(22, 32, 49),
		muted: style.RGB(68, 83, 104), accent: style.RGB(91, 33, 182),
		soft: style.RGB(83, 86, 144), green: style.RGB(6, 95, 70),
		amber: style.RGB(146, 64, 14),
	}
	selection = style.RGB(67, 56, 202)
	accent    = style.S().Background(selection).Foreground(light.canvas)
	row       = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow)
	column    = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn)
	list      = style.S().Flex(1).Overflow(style.OverflowAuto)
	field     = style.S().Padding(0, 1).FocusVisible(accent)
	workbench = kitex.CreateContext(viewState{colors: dark})
)

type viewState struct {
	colors   *palette
	path     string
	switched bool
}

type StageAppStyle struct {
	Root style.Style
}

var stageAppStyle = StageAppStyle{
	Root: row.
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		BorderCollapse(style.BorderCollapse),
}

type StageAppProps struct {
	Stage *stage.Stage
}

var StageApp = kitex.FC("StageApp", func(p StageAppProps) kitex.Node {
	s := stageAppStyle
	active, selectScene := kitex.UseState(0)
	switched, setSwitched := kitex.UseState(false)
	expanded, setExpanded := kitex.UseState(map[string]bool{})
	globals, setGlobals := kitex.UseState(map[string]any{})
	filter, setFilter := kitex.UseState("")
	root := kitex.UseRef[*element.BoxElement](nil)
	input := kitex.UseRef[*element.InputElement](nil)

	current := active()
	tree := buildTree(p.Stage.Scenes(), expanded(), filter())
	view := viewState{colors: themeFor(p.Stage.Globals(), globals()), switched: switched()}
	area := PlayableAreaProps{
		Key: "scene-" + strconv.Itoa(current), Decorator: p.Stage.Decorator(),
		Globals: p.Stage.Globals(), GlobalValues: globals(),
	}
	if current < len(tree.scenes) {
		ref := tree.scenes[current]
		area.Scene = ref.scene
		view.path = strings.ReplaceAll(ref.path, "/", " › ")
	}

	activate := func(index int) {
		next := maps.Clone(expanded())
		expandPath(next, tree.scenes[index].path)
		setExpanded(next)
		if index != active() {
			setSwitched(true)
			selectScene(index)
		}
	}

	choose := func(item treeItem) {
		if item.path == "" {
			activate(item.index)
			return
		}
		next := maps.Clone(expanded())
		next[item.path] = !item.open
		setExpanded(next)
	}

	area.SetGlobalVal = func(name string, value any) {
		next := maps.Clone(globals())
		next[name] = value
		setGlobals(next)
	}

	kitex.UseLayoutEffect(func() {
		if root.Current != nil {
			root.Current.SetTabIndex(0)
			root.Current.Focus()
		}
	})

	kitex.UseLayoutEffectEveryRenderCleanup(func() func() {
		if root.Current == nil || root.Current.OwnerDocument() == nil {
			return nil
		}
		onKey := func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok || input.Current == nil {
				return
			}
			target, ok := e.Target().(dom.Element)
			typing := ok && target.TagName() == "input"
			switch {
			case ke.MatchString("/") && !typing:
				input.Current.Focus()
			case typing && (ke.MatchString("escape") || ke.MatchString("esc")):
				input.Current.Blur()
				root.Current.SetTabIndex(0)
				root.Current.Focus()
			case typing && ke.MatchString("enter") && target == input.Current:
				input.Current.Blur()
			case !typing && current < len(tree.scenes) && ke.MatchString("left"):
				next := maps.Clone(expanded())
				next[tree.scenes[current].path] = false
				setExpanded(next)
			case !typing && current < len(tree.scenes) && ke.MatchString("right"):
				activate(current)
			default:
				up := ke.MatchString("up") || (!typing && ke.MatchString("k"))
				down := ke.MatchString("down") || (!typing && ke.MatchString("j"))
				if !up && !down {
					return
				}
				order := tree.navigation
				if ke.MatchString("up") || ke.MatchString("down") {
					order = tree.visibleScenes()
				}
				pos := slices.Index(order, active()) + 1
				if up {
					pos -= 2
				}
				if pos >= 0 && pos < len(order) {
					activate(order[pos])
				}
			}
			e.PreventDefault()
		}
		sub := root.Current.OwnerDocument().AddEventListener(event.EventKeyDown, onKey)
		return sub.Cancel
	})

	return workbench.Provider(view,
		term.Box(term.BoxProps{Ref: root, Style: s.Root.Foreground(view.colors.text)},
			sidebar.Props(sidebarProps{
				Input: input, Query: filter(), OnFilter: setFilter,
				Items: tree.items, Active: current, OnChoose: choose,
			}),
			kitex.IfElseFn(area.Scene != nil, func() kitex.Node {
				return PlayableArea.Props(area)
			}, func() kitex.Node {
				return term.Box.Style(defaultPlayableAreaStyle.Root.Background(view.colors.canvas),
					kitex.Text("Select a scene to start"),
				)
			}),
		),
	)
})

type sidebarStyle struct {
	Root, Heading, Filter, List, Divider style.Style
}

var defaultSidebarStyle = sidebarStyle{
	Root: column.
		Width(style.Pct(25)).
		Height(style.Pct(100)).
		MinWidth(style.Cells(0)).
		Padding(1, 0),
	Heading: style.S().Padding(0, 2).MarginBottom(1),
	Filter:  field.Width(style.Pct(100)).Padding(0, 2).MarginBottom(1),
	List:    list.ScrollbarY(false),
	Divider: style.S().
		Width(style.Cells(1)).
		Height(style.Pct(100)).
		MarginLeft(-1),
}

type sidebarProps struct {
	Input    kitex.Ref[*element.InputElement]
	Query    string
	OnFilter func(string)
	Items    []treeItem
	Active   int
	OnChoose func(treeItem)
}

var sidebar = kitex.FC("Sidebar", func(p sidebarProps) kitex.Node {
	s := defaultSidebarStyle
	c := kitex.UseContext(workbench).colors
	divider := s.Divider.BorderRight(true, style.BorderSingle, c.line)
	filter := s.Filter.Background(c.field).Foreground(c.text)

	return kitex.Fragment(
		term.Box.Style(s.Root.Background(c.sidebar),
			term.Box.Style(s.Heading.Foreground(c.muted),
				kitex.Text("SCENES"),
			),
			term.Input(term.InputProps{
				Ref:           p.Input,
				Value:         p.Query,
				Placeholder:   "Filter (press /)...",
				Style:         filter,
				OnValueChange: p.OnFilter,
			}),
			term.Box.Style(s.List,
				kitex.Map(p.Items, func(item treeItem, _ int) kitex.Node {
					return treeRow.Props(treeRowProps{
						Item:     item,
						Active:   p.Active,
						OnChoose: p.OnChoose,
					})
				}),
			),
		),
		term.Box.Style(divider),
	)
})

type treeRowStyle struct {
	Group, Scene, Selected style.Style
}

var defaultTreeRowStyle = treeRowStyle{
	Group:    style.S().Width(style.Pct(100)).Bold(true),
	Scene:    style.S().Width(style.Pct(100)).Bold(false),
	Selected: accent.Width(style.Pct(100)).Bold(false),
}

type treeRowProps struct {
	Item     treeItem
	Active   int
	OnChoose func(treeItem)
}

var treeRow = kitex.FC("TreeRow", func(p treeRowProps) kitex.Node {
	s := defaultTreeRowStyle
	c := kitex.UseContext(workbench).colors
	item := p.Item
	marker := "· "
	box := s.Scene.Foreground(c.muted)
	if item.path != "" {
		box = s.Group.Foreground(c.text)
		marker = "▸ "
		if item.open {
			marker = "▾ "
		}
	} else if item.index == p.Active {
		box = s.Selected
	}
	box = box.PaddingLeft(2 + 2*item.depth)

	choose := func(*event.MouseEvent) {
		p.OnChoose(item)
	}

	return term.Box(term.BoxProps{Style: box, OnClick: choose},
		kitex.IfElseFn(item.path != "", func() kitex.Node {
			return kitex.Fragment(
				term.Span.Style(style.S().Foreground(c.soft),
					kitex.Text(marker),
				),
				kitex.Text(item.label),
			)
		}, func() kitex.Node {
			return kitex.Text(marker + item.label)
		}),
	)
})

type treeItem struct {
	path, label  string
	depth, index int
	open         bool
}

type sceneRef struct {
	path  string
	scene *stage.Scene
}

type sceneTree struct {
	items      []treeItem
	scenes     []sceneRef
	navigation []int
}

type group struct {
	name, path string
	children   map[string]*group
	scenes     []stage.Scene
}

func (tree sceneTree) visibleScenes() []int {
	var visible []int
	for _, item := range tree.items {
		if item.path == "" {
			visible = append(visible, item.index)
		}
	}
	return visible
}

func buildTree(
	components map[string][]stage.Scene,
	expanded map[string]bool,
	query string,
) sceneTree {
	root := &group{}
	for name, scenes := range components {
		if name == "" {
			name = "Default"
		}
		parts := strings.Split(name, "/")
		if len(parts) <= 2 {
			parts = append([]string{"Default"}, parts...)
		}
		node := root
		for i, part := range parts {
			if node.children == nil {
				node.children = make(map[string]*group)
			}
			if node.children[part] == nil {
				node.children[part] = &group{name: part, path: strings.Join(parts[:i+1], "/")}
			}
			node = node.children[part]
		}
		node.scenes = scenes
	}

	query = strings.ToLower(query)
	var tree sceneTree
	var visit func(*group, int)
	visit = func(g *group, depth int) {
		start := len(tree.items)
		tree.items = append(tree.items, treeItem{path: g.path, label: g.name, depth: depth})
		for _, key := range slices.Sorted(maps.Keys(g.children)) {
			visit(g.children[key], depth+1)
		}
		match := strings.Contains(strings.ToLower(g.name), query)
		for i := range g.scenes {
			sc := &g.scenes[i]
			idx := len(tree.scenes)
			tree.scenes = append(tree.scenes, sceneRef{g.path, sc})
			if match || strings.Contains(strings.ToLower(sc.Name), query) {
				tree.navigation = append(tree.navigation, idx)
				item := treeItem{label: sc.Name, index: idx, depth: depth + 1}
				tree.items = append(tree.items, item)
			}
		}
		open, explicit := expanded[g.path]
		if query != "" {
			if !match && len(tree.items) == start+1 {
				tree.items = tree.items[:start]
				return
			}
			open = true
		} else if !explicit && len(tree.scenes) > 0 {
			open = strings.HasPrefix(tree.scenes[0].path+"/", g.path+"/")
		}
		tree.items[start].open = open
		if !open {
			tree.items = tree.items[:start+1]
		}
	}
	for _, key := range slices.Sorted(maps.Keys(root.children)) {
		visit(root.children[key], 0)
	}
	return tree
}

func expandPath(next map[string]bool, path string) {
	for path != "" {
		next[path] = true
		last := strings.LastIndexByte(path, '/')
		if last < 0 {
			return
		}
		path = path[:last]
	}
}

func themeFor(globals []stage.Control, values map[string]any) *palette {
	for _, g := range globals {
		if g.Name == "Theme" && controlValue(g, values) == "Light" {
			return light
		}
	}
	return dark
}

func renderUI(stg *stage.Stage) kitex.Node {
	return StageApp.Props(StageAppProps{Stage: stg})
}
