package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math/rand"
	"os"
	"slices"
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

// App is the portable Kitex root component for the unified Kitex showcase.
var App = kx.FC("KitexShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "kitex",
		Title:     "Kitex Reactive Components Showcase",
		Subtitle:  "List/Map · Hooks · Context · Refs · Effects · Reducer",
		Badge:     "KITE / KITEX",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	},
		kx.If(activeTab() == 0, func() kx.Node {
			return ListMapTab()
		}),
		kx.If(activeTab() == 1, func() kx.Node {
			return HooksTab()
		}),
		kx.If(activeTab() == 2, func() kx.Node {
			return ContextTab()
		}),
		kx.If(activeTab() == 3, func() kx.Node {
			return RefsTab()
		}),
		kx.If(activeTab() == 4, func() kx.Node {
			return EffectsTab()
		}),
		kx.If(activeTab() == 5, func() kx.Node {
			return ReducerTab()
		}),
	)
})

// ListMapTabStyle holds the styles of ListMapTab.
type ListMapTabStyle struct {
	Panel   st.Style
	Hint    st.Style
	Toolbar st.Style
	List    st.Style
	Add     st.Style
	Btn     st.Style
}

var listMapTabStyle = ListMapTabStyle{
	Panel:   demoutil.PanelStyle,
	Hint:    demoutil.HintStyle,
	Toolbar: demoutil.ToolbarStyle,
	List: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(1, 1).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.PanelBg),
	Add: demoutil.BtnActiveStyle,
	Btn: demoutil.BtnStyle,
}

// ListMapTab demonstrates keyed lists rendered with kitex.Map.
var ListMapTab = kx.FC("ListMapTab", func(kx.NoProps) kx.Node {
	s := listMapTabStyle
	getItems, setItems := kx.UseState([]itemData{
		{Key: "1", ID: "A"},
		{Key: "2", ID: "B"},
		{Key: "3", ID: "C"},
	})
	getNextID, setNextID := kx.UseState(4)

	deleteItem := func(key string) {
		setItems.Update(func(current []itemData) []itemData {
			return slices.DeleteFunc(slices.Clone(current), func(item itemData) bool {
				return item.Key == key
			})
		})
	}

	addItem := func() {
		nid := getNextID()
		label := string(rune('A' + (nid-1)%26))
		if nid > 26 {
			label = fmt.Sprintf("%s%d", label, nid)
		}

		setItems.Update(func(items []itemData) []itemData {
			return append(slices.Clone(items), itemData{
				Key: fmt.Sprintf("%d", nid),
				ID:  label,
			})
		})
		setNextID.Update(func(n int) int {
			return n + 1
		})
	}

	reverseItems := func() {
		setItems.Update(func(items []itemData) []itemData {
			reversed := slices.Clone(items)
			slices.Reverse(reversed)

			return reversed
		})
	}

	shuffleItems := func() {
		setItems.Update(func(items []itemData) []itemData {
			shuffled := slices.Clone(items)
			rand.Shuffle(len(shuffled), func(i, j int) {
				shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
			})

			return shuffled
		})
	}

	return term.Box(term.BoxProps{ID: "tab-panel-list", Style: s.Panel},
		demoutil.SectionCard(
			"kitex-list-card",
			"Kitex VDOM Reconciler Dashboard",
			"kitex.Map · UseState",
			term.Box.Style(s.Hint,
				kx.Text("Add, reverse, shuffle, or increment keyed items without "+
					"losing per-row state."),
			),
			term.Box.Style(s.Toolbar,
				term.Button(term.ButtonProps{
					ID:      "list-add-btn",
					OnPress: addItem,
					Style:   s.Add,
				},
					kx.Text(" Add Item "),
				),
				term.Button(term.ButtonProps{
					ID:      "list-reverse-btn",
					OnPress: reverseItems,
					Style:   s.Btn,
				},
					kx.Text(" Reverse List "),
				),
				term.Button(term.ButtonProps{
					ID:      "list-shuffle-btn",
					OnPress: shuffleItems,
					Style:   s.Btn,
				},
					kx.Text(" Shuffle List "),
				),
			),
			term.Box.Style(s.List,
				kx.Map(getItems(), func(item itemData, _ int) kx.Node {
					return ListItem.Props(ListItemProps{
						Key: item.Key,
						ID:  item.ID,
						OnDelete: func() {
							deleteItem(item.Key)
						},
					})
				}),
			),
		),
	)
})

// ListItemStyle holds the styles of ListItem.
type ListItemStyle struct {
	Row   st.Style
	Label st.Style
	Inc   st.Style
	Del   st.Style
}

var listItemStyle = ListItemStyle{
	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0).
		Padding(0, 1).
		Border(st.SingleBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),
	Label: st.S().Width(st.Pct(40)).Foreground(demoutil.White),
	Inc:   demoutil.BtnPrimaryStyle.Margin(0, 1, 0, 0),
	Del:   demoutil.BtnDangerStyle,
}

// ListItemProps configures ListItem.
type ListItemProps struct {
	Key      string
	ID       string
	OnDelete func()
}

// ListItem is a keyed row with its own click counter.
var ListItem = kx.FC("ListItem", func(p ListItemProps) kx.Node {
	s := listItemStyle
	getClicks, setClicks := kx.UseState(0)

	increment := func() {
		setClicks.Update(func(n int) int {
			return n + 1
		})
	}

	return term.Box.Style(s.Row,
		term.Span.Style(s.Label,
			kx.Textf("Item %s (Clicks: %d)", p.ID, getClicks()),
		),
		term.Button(term.ButtonProps{
			ID:      "list-inc-" + p.Key,
			OnPress: increment,
			Style:   s.Inc,
		},
			kx.Text(" +1 "),
		),
		term.Button(term.ButtonProps{
			ID:      "list-del-" + p.Key,
			OnPress: p.OnDelete,
			Style:   s.Del,
		},
			kx.Text(" Delete "),
		),
	)
})

// HooksTabStyle holds the styles of HooksTab.
type HooksTabStyle struct {
	Panel      st.Style
	Hint       st.Style
	Stage      st.Style
	LastKey    st.Style
	Btn        st.Style
	BtnFocused st.Style
}

var hooksTabStyle = HooksTabStyle{
	Panel: demoutil.PanelStyle,
	Hint:  demoutil.HintStyle,
	Stage: demoutil.StageStyle.AlignItems(st.AlignCenter),
	LastKey: st.S().
		Padding(0, 2).
		Border(st.SingleBorder().Color(demoutil.Line)).
		Background(demoutil.CardBg),
	Btn:        hooksButtonStyle(demoutil.Mint),
	BtnFocused: hooksButtonStyle(demoutil.Amber),
}

// HooksTab demonstrates UseRef, UseFocus and UseKeyboard.
var HooksTab = kx.FC("HooksTab", func(kx.NoProps) kx.Node {
	s := hooksTabStyle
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

	buttonStyle := s.Btn
	if isFocused {
		buttonStyle = s.BtnFocused
	}

	return term.Box(term.BoxProps{ID: "tab-panel-hooks", Style: s.Panel},
		demoutil.SectionCard(
			"kitex-hooks-card",
			"Kitex Convenience Hooks Demo",
			"UseRef · UseFocus · UseKeyboard",
			term.Box.Style(s.Hint,
				kx.Text("Press any key to update Last key · [Tab] moves focus onto "+
					"the button below."),
			),
			term.Box.Style(s.Stage,
				term.Box(term.BoxProps{ID: "hooks-last-key", Style: s.LastKey},
					kx.Textf("Last key: %s", getLastKey()),
				),
				term.Button(term.ButtonProps{
					ID:    "hooks-focus-btn",
					Ref:   buttonRef,
					Style: buttonStyle,
				},
					kx.Textf("Focused: %v", isFocused),
				),
			),
		),
	)
})

// ContextTabStyle holds the styles of ContextTab.
type ContextTabStyle struct {
	Panel      st.Style
	Toolbar    st.Style
	Provider   st.Style
	BtnPrimary st.Style
	Btn        st.Style
}

var contextTabStyle = ContextTabStyle{
	Panel:   demoutil.PanelStyle,
	Toolbar: demoutil.ToolbarStyle,
	Provider: st.S().
		Margin(1, 0, 0, 0).
		Padding(1, 1).
		Border(st.SingleBorder().Color(demoutil.Line)),
	BtnPrimary: demoutil.BtnPrimaryStyle,
	Btn:        demoutil.BtnStyle,
}

// ContextTab demonstrates nested context providers and consumers.
var ContextTab = kx.FC("ContextTab", func(kx.NoProps) kx.Node {
	s := contextTabStyle
	outerTheme, setOuterTheme := kx.UseState(themeDark)
	innerTheme, setInnerTheme := kx.UseState(themeBlue)

	toggleOuter := func() {
		setOuterTheme(nextTheme(outerTheme()))
	}

	toggleInner := func() {
		setInnerTheme(nextTheme(innerTheme()))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-context", Style: s.Panel},
		demoutil.SectionCard(
			"kitex-context-card",
			"Kitex Context System Demo",
			"CreateContext · UseContext",
			term.Box.Style(s.Toolbar,
				term.Button(term.ButtonProps{
					ID:      "ctx-toggle-outer",
					OnPress: toggleOuter,
					Style:   s.BtnPrimary,
				},
					kx.Text("Toggle Outer Theme"),
				),
				term.Button(term.ButtonProps{
					ID:      "ctx-toggle-inner",
					OnPress: toggleInner,
					Style:   s.Btn,
				},
					kx.Text("Toggle Inner Theme"),
				),
			),
			DefaultThemeConsumer(),
			themeContext.Provider(outerTheme(),
				term.Box.Style(s.Provider,
					kx.Textf("Outer Provider (Providing: %s)", outerTheme()),
					ThemeConsumer(),
					themeContext.Provider(innerTheme(),
						term.Box.Style(s.Provider,
							kx.Textf("Nested Inner Provider (Providing: %s)", innerTheme()),
							ThemeConsumer(),
						),
					),
				),
			),
		),
	)
})

// ThemeConsumer renders the theme provided by the nearest provider.
var ThemeConsumer = kx.FC("ThemeConsumer", func(kx.NoProps) kx.Node {
	theme := kx.UseContext(themeContext)

	return term.Box.Style(themeBoxStyle(theme),
		kx.Textf("Consumer (Current Theme: %s)", theme),
	)
})

// DefaultThemeConsumer renders the default theme from outside any provider.
var DefaultThemeConsumer = kx.FC("DefaultThemeConsumer", func(kx.NoProps) kx.Node {
	theme := kx.UseContext(themeContext)

	return term.Box.Style(themeBoxStyle(theme).Border(st.DoubleBorder()),
		kx.Textf("Default Consumer - Outside Provider (Theme: %s)", theme),
	)
})

// RefsTabStyle holds the styles of RefsTab.
type RefsTabStyle struct {
	Panel st.Style
}

var refsTabStyle = RefsTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// RefsTab demonstrates mutable refs and programmatic focus.
var RefsTab = kx.FC("RefsTab", func(kx.NoProps) kx.Node {
	s := refsTabStyle

	return term.Box(term.BoxProps{ID: "tab-panel-refs", Style: s.Panel},
		MutableRefCard(),
		FocusRefCard(),
	)
})

// MutableRefCardStyle holds the styles of MutableRefCard.
type MutableRefCardStyle struct {
	Hint       st.Style
	Row        st.Style
	BtnPrimary st.Style
	BtnActive  st.Style
}

var mutableRefCardStyle = MutableRefCardStyle{
	Hint:       demoutil.HintStyle,
	Row:        demoutil.RowStyle,
	BtnPrimary: demoutil.BtnPrimaryStyle,
	BtnActive:  demoutil.BtnActiveStyle,
}

// MutableRefCard shows a ref that changes without re-rendering.
var MutableRefCard = kx.FC("MutableRefCard", func(kx.NoProps) kx.Node {
	s := mutableRefCardStyle
	getRenderCount, setRenderCount := kx.UseState(1)
	clicksRef := kx.UseRef(0)

	incrementClicks := func() {
		clicksRef.Current++
	}

	forceRender := func() {
		setRenderCount(getRenderCount() + 1)
	}

	return demoutil.SectionCard(
		"kitex-refs-state",
		"Kitex Ref & Hook Demonstration",
		"UseRef (Mutable)",
		term.Box.Style(s.Hint,
			kx.Text("UseRef stores mutable values without re-rendering until "+
				"state forces a commit."),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Ref Clicks (won't update UI directly): %d", clicksRef.Current),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Total Renders (force-render to update UI): %d", getRenderCount()),
		),
		term.Box.Style(s.Row,
			term.Button(term.ButtonProps{
				ID:      "refs-inc-btn",
				OnPress: incrementClicks,
				Style:   s.BtnPrimary,
			},
				kx.Text(" Increment Ref Clicks "),
			),
			term.Button(term.ButtonProps{
				ID:      "refs-render-btn",
				OnPress: forceRender,
				Style:   s.BtnActive,
			},
				kx.Text(" Force Render "),
			),
		),
	)
})

// FocusRefCardStyle holds the styles of FocusRefCard.
type FocusRefCardStyle struct {
	Hint  st.Style
	Row   st.Style
	Input st.Style
	Btn   st.Style
}

var focusRefCardStyle = FocusRefCardStyle{
	Hint:  demoutil.HintStyle,
	Row:   demoutil.RowStyle,
	Input: demoutil.InputStyle.Width(st.Cells(38)),
	Btn:   demoutil.BtnStyle,
}

// FocusRefCard moves focus to an input through its element ref.
var FocusRefCard = kx.FC("FocusRefCard", func(kx.NoProps) kx.Node {
	s := focusRefCardStyle
	inputRef := kx.UseRef[el.Element](nil)

	focusInput := func() {
		if inputRef.Current == nil {
			return
		}

		if doc := inputRef.Current.OwnerDocument(); doc != nil {
			doc.Focus(inputRef.Current)
		}
	}

	return demoutil.SectionCard(
		"kitex-refs-dom",
		"DOM Element Ref Wiring & Programmatic Focus",
		"Ref · doc.Focus",
		term.Box.Style(s.Hint,
			kx.Text("Focus the input field programmatically using its Ref pointer:"),
		),
		term.Input(term.InputProps{
			ID:    "refs-input",
			Ref:   inputRef,
			Value: "Focus me programmatically!",
			Style: s.Input,
		}),
		term.Box.Style(s.Row,
			term.Button(term.ButtonProps{
				ID:      "refs-focus-btn",
				OnPress: focusInput,
				Style:   s.Btn,
			},
				kx.Text(" Focus Input Field via Ref "),
			),
		),
	)
})

// EffectsTabStyle holds the styles of EffectsTab.
type EffectsTabStyle struct {
	Panel      st.Style
	Title      st.Style
	Toolbar    st.Style
	BtnPrimary st.Style
	Btn        st.Style
}

var effectsTabStyle = EffectsTabStyle{
	Panel:      demoutil.PanelStyle.Gap(1, 0),
	Title:      demoutil.SectionTitleStyle,
	Toolbar:    demoutil.ToolbarStyle,
	BtnPrimary: demoutil.BtnPrimaryStyle,
	Btn:        demoutil.BtnStyle,
}

// EffectsTab demonstrates effect cleanup with a timer and a subscription.
var EffectsTab = kx.FC("EffectsTab", func(kx.NoProps) kx.Node {
	s := effectsTabStyle
	broker := kx.UseMemo(func() *pubSub {
		return &pubSub{}
	})
	getShowSub, setShowSub := kx.UseState(true)

	subBtnLabel := " Mount Subscription Component "
	if getShowSub() {
		subBtnLabel = " Unmount Subscription Component "
	}

	broadcast := func() {
		broker.Publish(publishPhrases[rand.Intn(len(publishPhrases))])
	}

	toggleSub := func() {
		setShowSub(!getShowSub())
	}

	return term.Box(term.BoxProps{ID: "tab-panel-effects", Style: s.Panel},
		term.Box.Style(s.Title,
			kx.Text("Kitex Effect Hooks & Lifecycle Demo"),
		),
		term.Box.Style(s.Toolbar,
			term.Button(term.ButtonProps{
				ID:      "effects-broadcast-btn",
				OnPress: broadcast,
				Style:   s.BtnPrimary,
			},
				kx.Text(" Broadcast Phrase "),
			),
			term.Button(term.ButtonProps{
				ID:      "effects-toggle-sub-btn",
				OnPress: toggleSub,
				Style:   s.Btn,
			},
				kx.Text(subBtnLabel),
			),
		),
		TimerComponent(),
		brokerContext.Provider(broker, kx.If(getShowSub(), SubscriptionComponent)),
	)
})

// TimerComponentStyle holds the styles of TimerComponent.
type TimerComponentStyle struct {
	Row    st.Style
	Pause  st.Style
	Resume st.Style
}

var timerComponentStyle = TimerComponentStyle{
	Row:    demoutil.RowStyle,
	Pause:  demoutil.BtnDangerStyle,
	Resume: demoutil.BtnActiveStyle,
}

// TimerComponent counts seconds with a ticker that is cleaned up on pause.
var TimerComponent = kx.FC("TimerComponent", func(kx.NoProps) kx.Node {
	s := timerComponentStyle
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
					setSeconds.Update(func(s int) int {
						return s + 1
					})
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
	btnStyle := s.Pause
	if !getIsActive() {
		statusText = "PAUSED"
		btnText = " Resume Timer "
		btnStyle = s.Resume
	}

	toggle := func() {
		setIsActive(!getIsActive())
	}

	return demoutil.SectionCard(
		"kitex-effects-timer",
		"1. UseEffect Timer Demonstration",
		"Ticker Cleanup",
		term.Box(term.BoxProps{},
			kx.Textf("Elapsed Time: %d seconds (%s)", getSeconds(), statusText),
		),
		term.Box.Style(s.Row,
			term.Button(term.ButtonProps{
				ID:      "effects-timer-btn",
				OnPress: toggle,
				Style:   btnStyle,
			},
				kx.Text(btnText),
			),
		),
	)
})

// SubscriptionComponent subscribes to the broker for as long as it is mounted.
var SubscriptionComponent = kx.FC("SubscriptionComponent", func(kx.NoProps) kx.Node {
	broker := kx.UseContext(brokerContext)
	getMessage, setMessage := kx.UseState("No broadcasts received yet.")
	getMsgCount, setMsgCount := kx.UseState(0)

	kx.UseEffectCleanup(func() func() {
		return broker.Subscribe(func(msg string) {
			setMessage(msg)
			setMsgCount.Update(func(c int) int {
				return c + 1
			})
		})
	})

	return demoutil.SectionCard(
		"kitex-effects-sub",
		"2. UseEffect Subscription Demonstration",
		"Pub/Sub Cleanup",
		term.Box(term.BoxProps{},
			kx.Textf("Last Broadcast: %s", getMessage()),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Total Messages Received: %d", getMsgCount()),
		),
	)
})

// ReducerTabStyle holds the styles of ReducerTab.
type ReducerTabStyle struct {
	Panel  st.Style
	Input  st.Style
	Row    st.Style
	Submit st.Style
	Reset  st.Style
}

var reducerTabStyle = ReducerTabStyle{
	Panel:  demoutil.PanelStyle,
	Input:  demoutil.InputStyle.Flex(1),
	Row:    demoutil.RowStyle,
	Submit: demoutil.BtnPrimaryStyle,
	Reset:  demoutil.BtnDangerStyle,
}

// ReducerTab demonstrates UseReducer with a small form.
var ReducerTab = kx.FC("ReducerTab", func(kx.NoProps) kx.Node {
	s := reducerTabStyle
	getState, dispatch := kx.UseReducer(formReducer, formState{
		Role: "Developer",
	})
	state := getState()

	setName := func(v string) {
		dispatch(formAction{Type: "SET_NAME", Value: v})
	}

	setEmail := func(v string) {
		dispatch(formAction{Type: "SET_EMAIL", Value: v})
	}

	setRole := func(role string) {
		dispatch(formAction{Type: "SET_ROLE", Value: role})
	}

	submit := func() {
		dispatch(formAction{Type: "SUBMIT"})
	}

	reset := func() {
		dispatch(formAction{Type: "RESET"})
	}

	return term.Box(term.BoxProps{ID: "tab-panel-reducer", Style: s.Panel},
		demoutil.SectionCard(
			"kitex-reducer-card",
			"Kitex VDOM UseReducer Form Demo",
			"UseReducer",
			FormField.Props(FormFieldProps{Label: "Name: "},
				term.Input(term.InputProps{
					ID:            "reducer-name",
					Value:         state.Name,
					OnValueChange: setName,
					Style:         s.Input,
				}),
			),
			FormField.Props(FormFieldProps{Label: "Email: "},
				term.Input(term.InputProps{
					ID:            "reducer-email",
					Value:         state.Email,
					OnValueChange: setEmail,
					Style:         s.Input,
				}),
			),
			FormField.Props(FormFieldProps{Label: "Role: "},
				RolePicker.Props(RolePickerProps{Role: state.Role, OnPick: setRole}),
			),
			term.Box.Style(s.Row,
				term.Button(term.ButtonProps{
					ID:      "reducer-submit",
					OnPress: submit,
					Style:   s.Submit,
				},
					kx.Text(" SUBMIT "),
				),
				term.Button(term.ButtonProps{
					ID:      "reducer-reset",
					OnPress: reset,
					Style:   s.Reset,
				},
					kx.Text(" RESET "),
				),
			),
			FormPreview.Props(FormPreviewProps{State: state}),
		),
	)
})

// FormFieldStyle holds the styles of FormField.
type FormFieldStyle struct {
	Row   st.Style
	Label st.Style
}

var formFieldStyle = FormFieldStyle{
	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)),
	Label: st.S().
		Width(st.Cells(9)).
		Foreground(demoutil.LabelStyle.ForegroundOpt().Value()),
}

// FormFieldProps configures FormField.
type FormFieldProps struct {
	Label string
}

// FormField puts a label beside a control.
var FormField = kx.FCC("FormField", func(p FormFieldProps, children ...kx.Node) kx.Node {
	s := formFieldStyle

	return term.Box.Style(s.Row,
		term.Span.Style(s.Label,
			kx.Text(p.Label),
		),
		kx.Fragment(children...),
	)
})

// RolePickerStyle holds the styles of RolePicker.
type RolePickerStyle struct {
	Row    st.Style
	Btn    st.Style
	Active st.Style
}

var rolePickerStyle = RolePickerStyle{
	Row:    st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow).Flex(1),
	Btn:    demoutil.BtnStyle.Margin(0, 1, 0, 0),
	Active: demoutil.BtnActiveStyle.Margin(0, 1, 0, 0),
}

// RolePickerProps configures RolePicker.
type RolePickerProps struct {
	Role   string
	OnPick func(role string)
}

// RolePicker chooses one role from a row of buttons.
var RolePicker = kx.FC("RolePicker", func(p RolePickerProps) kx.Node {
	s := rolePickerStyle

	return term.Box.Style(s.Row,
		kx.Map(roles, func(role string, _ int) kx.Node {
			style := s.Btn
			if p.Role == role {
				style = s.Active
			}

			return term.Button(term.ButtonProps{
				Key:   role,
				ID:    "reducer-role-" + role,
				Style: style,
				OnPress: func() {
					p.OnPick(role)
				},
			},
				kx.Text(" "+role+" "),
			)
		}),
	)
})

// FormPreviewStyle holds the styles of FormPreview.
type FormPreviewStyle struct {
	Stage st.Style
	Label st.Style
	Done  st.Style
}

var formPreviewStyle = FormPreviewStyle{
	Stage: demoutil.StageStyle,
	Label: demoutil.LabelStyle,
	Done:  st.S().Foreground(demoutil.Mint).Bold(true),
}

// FormPreviewProps configures FormPreview.
type FormPreviewProps struct {
	State formState
}

// FormPreview shows the live form state and a success notice after submit.
var FormPreview = kx.FC("FormPreview", func(p FormPreviewProps) kx.Node {
	s := formPreviewStyle

	return term.Box.Style(s.Stage,
		term.Span.Style(s.Label,
			kx.Text("State Live Preview:"),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Name:  %s", p.State.Name),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Email: %s", p.State.Email),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Role:  %s", p.State.Role),
		),
		kx.If(p.State.Submitted, func() kx.Node {
			return term.Box.Style(s.Done,
				kx.Text("Form Submitted Successfully!"),
			)
		}),
	)
})

var tabs = []demoutil.TabSpec{
	{ID: "list", Label: "1: List/Map"},
	{ID: "hooks", Label: "2: Hooks"},
	{ID: "context", Label: "3: Context"},
	{ID: "refs", Label: "4: Refs"},
	{ID: "effects", Label: "5: Effects"},
	{ID: "reducer", Label: "6: Reducer"},
}

type itemData struct {
	Key string
	ID  string
}

type demoTheme string

const (
	themeLight demoTheme = "light"
	themeDark  demoTheme = "dark"
	themeBlue  demoTheme = "blue"
)

var themeContext = kx.CreateContext(themeLight)

var roles = []string{"Developer", "Designer", "Manager"}

var publishPhrases = []string{
	"Hello from the outer bounds of Kitex!",
	"Effects are working cleanly in the event loop.",
	"Timers and subscriptions run asynchronously.",
	"Cleanups cancel tickers and listeners on unmount.",
	"Go-based Virtual DOM is responsive and reactive.",
}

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

func nextTheme(curr demoTheme) demoTheme {
	switch curr {
	case themeLight:
		return themeDark
	case themeDark:
		return themeBlue
	default:
		return themeLight
	}
}

func themeBoxStyle(theme demoTheme) st.Style {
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

func hooksButtonStyle(border color.Color) st.Style {
	return st.S().
		Width(st.Cells(26)).
		Height(st.Cells(3)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(border)).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White)
}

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
