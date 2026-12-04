package flight

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex/kitextest"

	"github.com/masterkeysrd/kite/kitex"
)

func BenchmarkStack_PushPop(b *testing.B) {
	hostRoot := kitextest.NewImmediateRoot()

	defer hostRoot.Unmount()

	var nav Navigator

	HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{Value: "home"},
			kitextest.Group(kitextest.Props{Value: "btn-home"}),
		)
	})

	DetailsView := kitex.FC("DetailsView", func(props struct{ ID string }) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{Value: "details"},
			kitextest.Group(kitextest.Props{Value: "btn-details"}),
		)
	})

	stack := Stack(StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(struct{ ID string }{ID: route.ID})
			default:
				return kitextest.Group(kitextest.Props{})
			}
		},
	})

	// Initial render
	hostRoot.Render(stack)

	for b.Loop() {
		nav.Push(DetailsRoute{ID: "test"})
		nav.Pop()
	}
}

func BenchmarkStack_Init(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		hostRoot := kitextest.NewImmediateRoot()

		HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
			return kitextest.Group(kitextest.Props{Value: "home"})
		})

		stack := Stack(StackProps{
			InitialRoute: HomeRoute{},
			RenderRoute: func(r Route) kitex.Node {
				return HomeView()
			},
		})

		b.StartTimer()
		hostRoot.Render(stack)
		b.StopTimer()

		hostRoot.Unmount()
	}
}
