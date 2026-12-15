package promise_test

import (
	"context"
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/core/promise"
)

func ExampleNew() {
	port := promise.New(context.Background(), func(context.Context) (int, error) {
		return strconv.Atoi("8080")
	})

	value, err := port.Await(context.Background())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("port:", value)
	// Output: port: 8080
}
