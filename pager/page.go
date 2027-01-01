package pager

import "errors"

// ErrPageOutOfRange 页码超出允许范围（page<0 或 page>maxPage）
var ErrPageOutOfRange = errors.New("pager: page out of range")

// ParsePage 将页码/页大小换算为 offset/limit
// size<1 取 DefaultPageSize；maxSize>0 时 limit 收敛到 min(size, maxSize)，maxSize<=0 取 MaxPageSize 上限
// page==0 视为第 1 页；maxPage>0 时 page<0 或 page>maxPage 返回 ErrPageOutOfRange（此时 offset/limit 均为 0）
func ParsePage(page, size, maxPage, maxSize int) (offset, limit int, err error) {
	if size < 1 {
		size = DefaultPageSize
	}
	if maxSize <= 0 {
		maxSize = MaxPageSize
	}
	if size > maxSize {
		size = maxSize
	}

	if page == 0 {
		page = 1
	}
	if maxPage > 0 && (page < 0 || page > maxPage) {
		return 0, 0, ErrPageOutOfRange
	}

	return (page - 1) * size, size, nil
}
