package domain

// PageResult holds a 1-based paginated query result.
type PageResult[T any] struct {
	Total      int64 `json:"total"`
	Data       []T   `json:"data"`
	Size       int   `json:"size"`
	TotalPages int   `json:"totalPages"`
}

func NewPageResult[T any](items []T, total int64, size int) PageResult[T] {
	if items == nil {
		items = []T{}
	}
	totalPages := 0
	if size > 0 && total > 0 {
		totalPages = int((total + int64(size) - 1) / int64(size))
	}
	return PageResult[T]{
		Total:      total,
		Data:       items,
		Size:       size,
		TotalPages: totalPages,
	}
}
