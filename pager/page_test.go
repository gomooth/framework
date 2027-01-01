package pager

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParsePage(t *testing.T) {
	cases := []struct {
		name                   string
		page, size, maxP, maxS int
		wantOffset, wantLimit  int
		wantErr                error
	}{
		{"全零即首页默认页", 0, 0, 0, 0, 0, DefaultPageSize, nil},
		{"第二页", 2, 20, 10000, 100, 20, 20, nil},
		{"size 超上限收敛", 1, 500, 10000, 100, 0, 100, nil},
		{"size<1 取默认", 3, -1, 0, 50, 40, DefaultPageSize, nil},
		{"maxSize<=0 取 MaxPageSize", 1, 600, 0, 0, 0, MaxPageSize, nil},
		{"page<0 越界", -1, 20, 100, 100, 0, 0, ErrPageOutOfRange},
		{"page>maxPage 越界", 101, 20, 100, 100, 0, 0, ErrPageOutOfRange},
		{"maxPage<=0 不限页", 999999, 20, 0, 100, (999999 - 1) * 20, 20, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			off, lim, err := ParsePage(c.page, c.size, c.maxP, c.maxS)
			assert.Equal(t, c.wantErr, err)
			assert.Equal(t, c.wantOffset, off)
			assert.Equal(t, c.wantLimit, lim)
		})
	}
}
