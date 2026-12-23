package common

import "strings"

type Pageable struct {
	Page int32
	Size int32
	Sort string
}

func NewPageable(page, size int32, sort, defaultSort string) *Pageable {
	if page < 0 {
		page = 0
	}

	if size <= 0 {
		size = 20
	}

	if strings.TrimSpace(sort) == "" {
		sort = defaultSort
	}

	return &Pageable{
		Page: page,
		Size: size,
		Sort: sort,
	}
}

func (p *Pageable) Limit() int64 {
	return int64(p.Size)
}

func (p *Pageable) Offset() int64 {
	return int64(p.Page) * int64(p.Size)
}

func (p *Pageable) TotalPages(totalElements int64) int32 {
	if totalElements <= 0 {
		return 0
	}

	if totalElements <= int64(p.Size) {
		return 1
	}

	result := int32(totalElements / int64(p.Size))

	if totalElements%int64(p.Size) > 0 {
		result += 1
	}

	return result
}

type Page[T any] struct {
	Pageable      *Pageable
	TotalElements int64
	TotalPages    int32
	First         bool
	Last          bool
	Content       []T
	Empty         bool
}

func NewPage[T any](pageable *Pageable, totalElements int64, content []T) *Page[T] {
	totalPages := pageable.TotalPages(totalElements)

	return &Page[T]{
		Pageable:      pageable,
		TotalElements: totalElements,
		TotalPages:    totalPages,
		First:         pageable.Page == 0,
		Last:          pageable.Page == totalPages-1 || totalPages == 0,
		Content:       content,
		Empty:         len(content) == 0,
	}
}
