package data_structs

import (
	"errors"
)

var ErrInvalidCapacity = errors.New("ring buffer capacity must be greater than zero")

type RingBuffer[T any] struct {
	buffer []T
	head   int
	size   int
}

func NewRingBuffer[T any](capacity int) (*RingBuffer[T], error) {
	if capacity <= 0 {
		return nil, ErrInvalidCapacity
	}

	return &RingBuffer[T]{
		buffer: make([]T, capacity),
	}, nil
}

// Push inserts an element into the buffer.
// If the buffer is full, the oldest element is overwritten.
// It returns the overwritten element and true when an overwrite occurs.
func (r *RingBuffer[T]) Push(value T) (T, bool) {
	if r.size < len(r.buffer) {
		index := (r.head + r.size) % len(r.buffer)
		r.buffer[index] = value
		r.size++

		var zero T
		return zero, false
	}

	overwritten := r.buffer[r.head]
	r.buffer[r.head] = value
	r.head = (r.head + 1) % len(r.buffer)

	return overwritten, true
}

// Pop removes and returns the oldest element.
func (r *RingBuffer[T]) Pop() (T, bool) {
	var zero T

	if r.size == 0 {
		return zero, false
	}

	value := r.buffer[r.head]
	r.buffer[r.head] = zero

	r.head = (r.head + 1) % len(r.buffer)
	r.size--

	return value, true
}

// Peek returns the oldest element without removing it.
func (r *RingBuffer[T]) Peek() (T, bool) {
	var zero T

	if r.size == 0 {
		return zero, false
	}

	return r.buffer[r.head], true
}

// Len returns the number of elements currently stored.
func (r *RingBuffer[T]) Len() int {
	return r.size
}

// Cap returns the maximum capacity of the buffer.
func (r *RingBuffer[T]) Cap() int {
	return len(r.buffer)
}

// IsEmpty reports whether the buffer is empty.
func (r *RingBuffer[T]) IsEmpty() bool {
	return r.size == 0
}

// IsFull reports whether the buffer is full.
func (r *RingBuffer[T]) IsFull() bool {
	return r.size == len(r.buffer)
}

// Clear removes all elements from the buffer.
func (r *RingBuffer[T]) Clear() {
	var zero T

	for i := range r.buffer {
		r.buffer[i] = zero
	}

	r.head = 0
	r.size = 0
}
