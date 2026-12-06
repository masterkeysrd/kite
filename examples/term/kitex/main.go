package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math/rand"
	"os"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

var tabs = []demoutil.TabSpec{
	{ID: "list", Label: "1: List/Map"},
	{ID: "hooks", Label: "2: Hooks"},
	{ID: "context", Label: "3: Context"},
	{ID: "refs", Label: "4: Refs"},
	{ID: "effects", Label: "5: Effects"},
	{ID: "reducer", Label: "6: Reducer"},
}

// --- 1. List/Map Tab ---

var (
	itemRowStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			AlignItems(st.AlignCenter).
			Margin(0, 0, 1, 0).
			Padding(0, 1).
			Border(st.SingleBorder().Color(demoutil.Line)).
			Background(demoutil.StageBg)
	itemLabelStyle = st.S().Width(st.Percent(40)).Foreground(demoutil.White)
	listBoxStyle   = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Padding(1, 1).
			Border(st.RoundedBorder().Color(demoutil.Line)).
			Background(demoutil.PanelBg)
)

type itemData struct {
	Key string
	ID  string
}

type itemProps struct {
	Key      string
	ID       string
	OnDelete func()
}

var ListItem = kx.FC("ListItem", func(props itemProps) kx.Node {
	getClicks, setClicks := kx.UseState(0)

	return term.Box.Style(itemRowStyle,
		term.Span.Style(itemLabelStyle, kx.Textf("Item %s (Clicks: %d)", props.ID, getClicks())),
		term.Button(term.ButtonProps{
			ID:      "list-inc-" + props.Key,
			OnPress: func() { setClicks.Update(func(n int) int { return n + 1 }) },
			Style:   demoutil.BtnPrimaryStyle.Margin(0, 1, 0, 0),
		}, kx.Text(" +1 ")),
		term.Button(term.ButtonProps{
			ID:      "list-del-" + props.Key,
			OnPress: props.OnDelete,
			Style:   demoutil.BtnDangerStyle,
		}, kx.Text(" Delete ")),
	)
})

var ListMapTab = kx.FC("ListMapTab", func(kx.NoProps) kx.Node {
	getItems, setItems := kx.UseState([]itemData{
		{Key: "1", ID: "A"},
		{Key: "2", ID: "B"},
		{Key: "3", ID: "C"},
	})
	getNextID, setNextID := kx.UseState(4)

	handleDelete := func(key string) {
		setItems.Update(func(current []itemData) []itemData {
			nextItems := make([]itemData, 0, len(current))
			for _, item := range current {
				if item.Key != key {
					nextItems = append(nextItems, item)
				}
			}
			return nextItems
		})
	}

	renderItem := func(item itemData, _ int) kx.Node {
		k := item.Key
		return ListItem.Props(itemProps{
			Key:      k,
			ID:       item.ID,
			OnDelete: func() { handleDelete(k) },
		})
	}

	return term.Box(term.BoxProps{ID: "tab-panel-list", Style: demoutil.PanelStyle},
		demoutil.SectionCard("kitex-list-card", "Kitex VDOM Reconciler Dashboard", "kitex.Map · UseState",
			term.Box.Style(demoutil.HintStyle, kx.Text("Add, reverse, shuffle, or increment keyed items without losing per-row state.")),
			term.Box.Style(demoutil.ToolbarStyle,
				term.Button(term.ButtonProps{
					ID: "list-add-btn",
					OnPress: func() {
						nid := getNextID()
						label := string(rune('A' + (nid-1)%26))
						if nid > 26 {
							label = fmt.Sprintf("%s%d", label, nid)
						}
						setItems.Update(func(items []itemData) []itemData {
							return append(items, itemData{Key: fmt.Sprintf("%d", nid), ID: label})
						})
						setNextID.Update(func(n int) int { return n + 1 })
					},
					Style: demoutil.BtnActiveStyle,
				}, kx.Text(" Add Item ")),
				term.Button(term.ButtonProps{
					ID: "list-reverse-btn",
					OnPress: func() {
						setItems.Update(func(items []itemData) []itemData {
							n := len(items)
							reversed := make([]itemData, n)
							for i, item := range items {
								reversed[n-1-i] = item
							}
							return reversed
						})
					},
					Style: demoutil.BtnStyle,
				}, kx.Text(" Reverse List ")),
				term.Button(term.ButtonProps{
					ID: "list-shuffle-btn",
					OnPress: func() {
						setItems.Update(func(items []itemData) []itemData {
							n := len(items)
							shuffled := make([]itemData, n)
							copy(shuffled, items)
							rand.Shuffle(n, func(i, j int) {
								shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
							})
							return shuffled
						})
					},
					Style: demoutil.BtnStyle,
				}, kx.Text(" Shuffle List ")),
			),
			term.Box.Style(listBoxStyle, kx.Map(getItems(), renderItem)),
		),
	)
})

// --- 2. Hooks Tab ---

var HooksTab = kx.FC("HooksTab", func(kx.NoProps) kx.Node {
	buttonRef := kx.UseRef[dom.Element](nil)
	isFocused := term.UseFocus(buttonRef)
	getLastKey, setLastKey := kx.UseState("None")

	term.UseKeyboard(func(e event.KeyEvent) {
		if e.Text != "" {
			setLastKey(e.Text)
		} else {
			setLastKey(fmt.Sprintf("Code(%d)", e.Code))
		}
	})

	borderColor := demoutil.Mint
	if isFocused {
		borderColor = demoutil.Amber
	}

	return term.Box(term.BoxProps{ID: "tab-panel-hooks", Style: demoutil.PanelStyle},
		demoutil.SectionCard("kitex-hooks-card", "Kitex Convenience Hooks Demo", "UseRef · UseFocus · UseKeyboard",
			term.Box.Style(demoutil.HintStyle, kx.Text("Press any key to update Last key · [Tab] moves focus onto the button below.")),
			term.Box.Style(demoutil.StageStyle.AlignItems(st.AlignCenter),
				term.Box(term.BoxProps{
					ID:    "hooks-last-key",
					Style: st.S().Padding(0, 2).Border(st.SingleBorder().Color(demoutil.Line)).Background(demoutil.CardBg),
				}, kx.Textf("Last key: %s", getLastKey())),
				term.Button(term.ButtonProps{
					ID:  "hooks-focus-btn",
					Ref: buttonRef,
					Style: st.S().
						Width(st.Cells(26)).
						Height(st.Cells(3)).
						Padding(0, 1).
						Border(st.SingleBorder().Color(borderColor)).
						Background(demoutil.ControlBg).
						Foreground(demoutil.White),
				}, kx.Textf("Focused: %v", isFocused)),
			),
		),
	)
})

// --- 3. Context Tab ---

type demoTheme string

const (
	themeLight demoTheme = "light"
	themeDark  demoTheme = "dark"
	themeBlue  demoTheme = "blue"
)

var themeContext = kx.CreateContext(themeLight)

func getThemeBoxStyle(theme demoTheme) st.Style {
	var bg, fg color.Color
	switch theme {
	case themeDark:
		bg = st.RGB(25, 25, 34)
		fg = st.RGB(240, 240, 245)
	case themeBlue:
		bg = st.RGB(15, 35, 75)
		fg = st.RGB(210, 230, 255)
	default:
		bg = st.RGB(240, 242, 248)
		fg = st.RGB(24, 24, 30)
	}
	return st.S().
		Margin(1, 0, 0, 0).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(bg).
		Foreground(fg)
}

var ThemeConsumer = kx.FC("ThemeConsumer", func(kx.NoProps) kx.Node {
	theme := kx.UseContext(themeContext)
	return term.Box.Style(getThemeBoxStyle(theme),
		kx.Textf("Consumer (Current Theme: %s)", theme),
	)
})

var DefaultThemeConsumer = kx.FC("DefaultThemeConsumer", func(kx.NoProps) kx.Node {
	theme := kx.UseContext(themeContext)
	return term.Box.Style(getThemeBoxStyle(theme).Border(st.DoubleBorder()),
		kx.Textf("Default Consumer - Outside Provider (Theme: %s)", theme),
	)
})

var ContextTab = kx.FC("ContextTab", func(kx.NoProps) kx.Node {
	outerTheme, setOuterTheme := kx.UseState(themeDark)
	innerTheme, setInnerTheme := kx.UseState(themeBlue)

	cycleTheme := func(curr demoTheme) demoTheme {
		switch curr {
		case themeLight:
			return themeDark
		case themeDark:
			return themeBlue
		default:
			return themeLight
		}
	}

	providerBoxStyle := st.S().Margin(1, 0, 0, 0).Padding(1, 1).Border(st.SingleBorder().Color(demoutil.Line))

	return term.Box(term.BoxProps{ID: "tab-panel-context", Style: demoutil.PanelStyle},
		demoutil.SectionCard("kitex-context-card", "Kitex Context System Demo", "CreateContext · UseContext",
			term.Box.Style(demoutil.ToolbarStyle,
				term.Button(term.ButtonProps{
					ID:      "ctx-toggle-outer",
					OnPress: func() { setOuterTheme(cycleTheme(outerTheme())) },
					Style:   demoutil.BtnPrimaryStyle,
				}, kx.Text("Toggle Outer Theme")),
				term.Button(term.ButtonProps{
					ID:      "ctx-toggle-inner",
					OnPress: func() { setInnerTheme(cycleTheme(innerTheme())) },
					Style:   demoutil.BtnStyle,
				}, kx.Text("Toggle Inner Theme")),
			),
			DefaultThemeConsumer(),
			themeContext.Provider(outerTheme(),
				term.Box.Style(providerBoxStyle,
					kx.Textf("Outer Provider (Providing: %s)", outerTheme()),
					ThemeConsumer(),
					themeContext.Provider(innerTheme(),
						term.Box.Style(providerBoxStyle,
							kx.Textf("Nested Inner Provider (Providing: %s)", innerTheme()),
							ThemeConsumer(),
						),
					),
				),
			),
		),
	)
})

// --- 4. Refs Tab ---

var RefsTab = kx.FC("RefsTab", func(kx.NoProps) kx.Node {
	getRenderCount, setRenderCount := kx.UseState(1)
	clicksRef := kx.UseRef(0)
	inputRef := kx.UseRef[el.Element](nil)

	return term.Box(term.BoxProps{ID: "tab-panel-refs", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("kitex-refs-state", "Kitex Ref & Hook Demonstration", "UseRef (Mutable)",
			term.Box.Style(demoutil.HintStyle,
				kx.Text("UseRef stores mutable values without re-rendering until state forces a commit.")),
			term.Box(term.BoxProps{}, kx.Textf("Ref Clicks (won't update UI directly): %d", clicksRef.Current)),
			term.Box(term.BoxProps{}, kx.Textf("Total Renders (force-render to update UI): %d", getRenderCount())),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:      "refs-inc-btn",
					OnPress: func() { clicksRef.Current++ },
					Style:   demoutil.BtnPrimaryStyle,
				}, kx.Text(" Increment Ref Clicks ")),
				term.Button(term.ButtonProps{
					ID:      "refs-render-btn",
					OnPress: func() { setRenderCount(getRenderCount() + 1) },
					Style:   demoutil.BtnActiveStyle,
				}, kx.Text(" Force Render ")),
			),
		),
		demoutil.SectionCard("kitex-refs-dom", "DOM Element Ref Wiring & Programmatic Focus", "Ref · doc.Focus",
			term.Box.Style(demoutil.HintStyle,
				kx.Text("Focus the input field programmatically using its Ref pointer:")),
			term.Input(term.InputProps{
				ID:    "refs-input",
				Ref:   inputRef,
				Value: "Focus me programmatically!",
				Style: demoutil.InputStyle.Width(st.Cells(38)),
			}),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID: "refs-focus-btn",
					OnPress: func() {
						if inputRef.Current != nil {
							if doc := inputRef.Current.OwnerDocument(); doc != nil {
								doc.Focus(inputRef.Current)
							}
						}
					},
					Style: demoutil.BtnStyle,
				}, kx.Text(" Focus Input Field via Ref ")),
			),
		),
	)
})

// --- 5. Effects Tab ---

type pubSub struct {
	mu   sync.Mutex
	subs map[int]func(string)
	next int
}

func (ps *pubSub) Subscribe(fn func(string)) func() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.subs == nil {
		ps.subs = make(map[int]func(string))
	}
	idx := ps.next
	ps.next++
	ps.subs[idx] = fn
	return func() {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		delete(ps.subs, idx)
	}
}

func (ps *pubSub) Publish(msg string) {
	ps.mu.Lock()
	subs := make([]func(string), 0, len(ps.subs))
	for _, sub := range ps.subs {
		if sub != nil {
			subs = append(subs, sub)
		}
	}
	ps.mu.Unlock()
	for _, sub := range subs {
		sub(msg)
	}
}

var brokerContext = kx.CreateContext[*pubSub](nil)

var TimerComponent = kx.FC("TimerComponent", func(kx.NoProps) kx.Node {
	getSeconds, setSeconds := kx.UseState(0)
	getIsActive, setIsActive := kx.UseState(true)

	kx.UseEffectCleanup(func() func() {
		if !getIsActive() {
			return func() {}
		}
		ticker := time.NewTicker(time.Second)
		done := make(chan struct{})

		go func() {
			for {
				select {
				case <-ticker.C:
					setSeconds.Update(func(s int) int { return s + 1 })
				case <-done:
					return
				}
			}
		}()

		return func() {
			ticker.Stop()
			close(done)
		}
	}, getIsActive())

	statusText := "RUNNING"
	btnText := " Pause Timer "
	btnStyle := demoutil.BtnDangerStyle
	if !getIsActive() {
		statusText = "PAUSED"
		btnText = " Resume Timer "
		btnStyle = demoutil.BtnActiveStyle
	}

	return demoutil.SectionCard("kitex-effects-timer", "1. UseEffect Timer Demonstration", "Ticker Cleanup",
		term.Box(term.BoxProps{}, kx.Textf("Elapsed Time: %d seconds (%s)", getSeconds(), statusText)),
		term.Box.Style(demoutil.RowStyle,
			term.Button(term.ButtonProps{
				ID:      "effects-timer-btn",
				OnPress: func() { setIsActive(!getIsActive()) },
				Style:   btnStyle,
			}, kx.Text(btnText)),
		),
	)
})

var SubscriptionComponent = kx.FC("SubscriptionComponent", func(kx.NoProps) kx.Node {
	broker := kx.UseContext(brokerContext)
	getMessage, setMessage := kx.UseState("No broadcasts received yet.")
	getMsgCount, setMsgCount := kx.UseState(0)

	kx.UseEffectCleanup(func() func() {
		return broker.Subscribe(func(msg string) {
			setMessage(msg)
			setMsgCount.Update(func(c int) int { return c + 1 })
		})
	})

	return demoutil.SectionCard("kitex-effects-sub", "2. UseEffect Subscription Demonstration", "Pub/Sub Cleanup",
		term.Box(term.BoxProps{}, kx.Textf("Last Broadcast: %s", getMessage())),
		term.Box(term.BoxProps{}, kx.Textf("Total Messages Received: %d", getMsgCount())),
	)
})

var EffectsTab = kx.FC("EffectsTab", func(kx.NoProps) kx.Node {
	broker := kx.UseMemo(func() *pubSub { return &pubSub{} })
	getShowSub, setShowSub := kx.UseState(true)

	publishPhrases := []string{
		"Hello from the outer bounds of Kitex!",
		"Effects are working cleanly in the event loop.",
		"Timers and subscriptions run asynchronously.",
		"Cleanups cancel tickers and listeners on unmount.",
		"Go-based Virtual DOM is responsive and reactive.",
	}

	subBtnLabel := " Mount Subscription Component "
	if getShowSub() {
		subBtnLabel = " Unmount Subscription Component "
	}

	return term.Box(term.BoxProps{ID: "tab-panel-effects", Style: demoutil.PanelStyle.Gap(1, 0)},
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("Kitex Effect Hooks & Lifecycle Demo")),
		term.Box.Style(demoutil.ToolbarStyle,
			term.Button(term.ButtonProps{
				ID: "effects-broadcast-btn",
				OnPress: func() {
					broker.Publish(publishPhrases[rand.Intn(len(publishPhrases))])
				},
				Style: demoutil.BtnPrimaryStyle,
			}, kx.Text(" Broadcast Phrase ")),
			term.Button(term.ButtonProps{
				ID:      "effects-toggle-sub-btn",
				OnPress: func() { setShowSub(!getShowSub()) },
				Style:   demoutil.BtnStyle,
			}, kx.Text(subBtnLabel)),
		),
		TimerComponent(),
		brokerContext.Provider(broker, kx.If(getShowSub(), SubscriptionComponent)),
	)
})

// --- 6. Reducer Tab ---

type formState struct {
	Name      string
	Email     string
	Role      string
	Submitted bool
}

type formAction struct {
	Type  string
	Value string
}

func formReducer(state formState, action formAction) formState {
	switch action.Type {
	case "SET_NAME":
		state.Name = action.Value
		state.Submitted = false
	case "SET_EMAIL":
		state.Email = action.Value
		state.Submitted = false
	case "SET_ROLE":
		state.Role = action.Value
		state.Submitted = false
	case "SUBMIT":
		state.Submitted = true
	case "RESET":
		state.Name = ""
		state.Email = ""
		state.Role = "Developer"
		state.Submitted = false
	}
	return state
}

var ReducerTab = kx.FC("ReducerTab", func(kx.NoProps) kx.Node {
	getState, dispatch := kx.UseReducer(formReducer, formState{
		Role: "Developer",
	})
	state := getState()

	fieldRow := st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100))
	labelCol := st.S().Width(st.Cells(9)).Foreground(demoutil.LabelStyle.ForegroundOpt().Value())

	roleButton := func(role string) kx.Node {
		s := demoutil.BtnStyle.Margin(0, 1, 0, 0)
		if state.Role == role {
			s = demoutil.BtnActiveStyle.Margin(0, 1, 0, 0)
		}
		return term.Button(term.ButtonProps{
			Key:     role,
			ID:      "reducer-role-" + role,
			OnPress: func() { dispatch(formAction{Type: "SET_ROLE", Value: role}) },
			Style:   s,
		}, kx.Text(" "+role+" "))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-reducer", Style: demoutil.PanelStyle},
		demoutil.SectionCard("kitex-reducer-card", "Kitex VDOM UseReducer Form Demo", "UseReducer",
			term.Box.Style(fieldRow,
				term.Span.Style(labelCol, kx.Text("Name: ")),
				term.Input(term.InputProps{
					ID:            "reducer-name",
					Value:         state.Name,
					OnValueChange: func(v string) { dispatch(formAction{Type: "SET_NAME", Value: v}) },
					Style:         demoutil.InputStyle.Flex(1),
				}),
			),
			term.Box.Style(fieldRow,
				term.Span.Style(labelCol, kx.Text("Email: ")),
				term.Input(term.InputProps{
					ID:            "reducer-email",
					Value:         state.Email,
					OnValueChange: func(v string) { dispatch(formAction{Type: "SET_EMAIL", Value: v}) },
					Style:         demoutil.InputStyle.Flex(1),
				}),
			),
			term.Box.Style(fieldRow,
				term.Span.Style(labelCol, kx.Text("Role: ")),
				term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow).Flex(1),
					roleButton("Developer"),
					roleButton("Designer"),
					roleButton("Manager"),
				),
			),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:      "reducer-submit",
					OnPress: func() { dispatch(formAction{Type: "SUBMIT"}) },
					Style:   demoutil.BtnPrimaryStyle,
				}, kx.Text(" SUBMIT ")),
				term.Button(term.ButtonProps{
					ID:      "reducer-reset",
					OnPress: func() { dispatch(formAction{Type: "RESET"}) },
					Style:   demoutil.BtnDangerStyle,
				}, kx.Text(" RESET ")),
			),
			term.Box.Style(demoutil.StageStyle,
				term.Span.Style(demoutil.LabelStyle, kx.Text("State Live Preview:")),
				term.Box(term.BoxProps{}, kx.Textf("Name:  %s", state.Name)),
				term.Box(term.BoxProps{}, kx.Textf("Email: %s", state.Email)),
				term.Box(term.BoxProps{}, kx.Textf("Role:  %s", state.Role)),
				kx.If(state.Submitted, func() kx.Node {
					return term.Box.Style(st.S().Foreground(demoutil.Mint).Bold(true),
						kx.Text("Form Submitted Successfully!"))
				}),
			),
		),
	)
})

// App is the portable Kitex root component for the unified Kitex showcase.
var App = kx.FC("KitexShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	var activeContent kx.Node
	switch activeTab() {
	case 0:
		activeContent = ListMapTab()
	case 1:
		activeContent = HooksTab()
	case 2:
		activeContent = ContextTab()
	case 3:
		activeContent = RefsTab()
	case 4:
		activeContent = EffectsTab()
	case 5:
		activeContent = ReducerTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "kitex",
		Title:     "Kitex Reactive Components Showcase",
		Subtitle:  "List/Map · Hooks · Context · Refs · Effects · Reducer",
		Badge:     "KITE / KITEX",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, activeContent)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–6", "switch tab"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(AppWithBar())

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
