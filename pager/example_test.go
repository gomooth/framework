package pager_test

import (
	"fmt"

	"github.com/gomooth/framework/pager"
)

func ExampleParseSorts() {
	sorters := pager.ParseSorts("+name,-created_at")
	fmt.Println(len(sorters))
	// Output: 2
}
