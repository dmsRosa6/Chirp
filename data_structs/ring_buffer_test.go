package data_structs

import (
	"errors"
	"testing"
)

func TestNewRingBuffer(t *testing.T) {
	buffer, err := NewRingBuffer[int](5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if buffer.Cap() != 5 {
		t.Errorf("expected capacity 5, got %d", buffer.Cap())
	}

	if !buffer.IsEmpty() {
		t.Error("expected buffer to be empty")
	}

	if buffer.IsFull() {
		t.Error("expected buffer not to be full")
	}
}

func TestNewRingBufferInvalidCapacity(t *testing.T) {
	tests := []int{0, -1, -10}

	for _, capacity := range tests {
		_, err := NewRingBuffer[int](capacity)

		if !errors.Is(err, ErrInvalidCapacity) {
			t.Errorf(
				"expected ErrInvalidCapacity for capacity %d, got %v",
				capacity,
				err,
			)
		}
	}
}

func TestPushAndPop(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	buffer.Push(10)
	buffer.Push(20)
	buffer.Push(30)

	if buffer.Len() != 3 {
		t.Fatalf("expected length 3, got %d", buffer.Len())
	}

	expected := []int{10, 20, 30}

	for _, want := range expected {
		got, ok := buffer.Pop()

		if !ok {
			t.Fatal("expected value, got empty buffer")
		}

		if got != want {
			t.Errorf("expected %d, got %d", want, got)
		}
	}

	if !buffer.IsEmpty() {
		t.Error("expected buffer to be empty after popping all elements")
	}
}

func TestPopEmptyBuffer(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	_, ok := buffer.Pop()

	if ok {
		t.Error("expected Pop to fail on empty buffer")
	}
}

func TestPeek(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	buffer.Push(10)
	buffer.Push(20)

	got, ok := buffer.Peek()

	if !ok {
		t.Fatal("expected Peek to return a value")
	}

	if got != 10 {
		t.Errorf("expected 10, got %d", got)
	}

	if buffer.Len() != 2 {
		t.Errorf("Peek should not remove elements, expected length 2, got %d", buffer.Len())
	}
}

func TestPeekEmptyBuffer(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	_, ok := buffer.Peek()

	if ok {
		t.Error("expected Peek to fail on empty buffer")
	}
}

func TestOverwriteOldest(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	buffer.Push(10)
	buffer.Push(20)
	buffer.Push(30)

	overwritten, dropped := buffer.Push(40)

	if !dropped {
		t.Fatal("expected an overwrite")
	}

	if overwritten != 10 {
		t.Errorf("expected overwritten value 10, got %d", overwritten)
	}

	expected := []int{20, 30, 40}

	for _, want := range expected {
		got, ok := buffer.Pop()

		if !ok {
			t.Fatal("unexpected empty buffer")
		}

		if got != want {
			t.Errorf("expected %d, got %d", want, got)
		}
	}
}

func TestRingBufferWrapAround(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	buffer.Push(10)
	buffer.Push(20)
	buffer.Push(30)

	buffer.Pop()
	buffer.Pop()

	buffer.Push(40)
	buffer.Push(50)

	expected := []int{30, 40, 50}

	for _, want := range expected {
		got, ok := buffer.Pop()

		if !ok {
			t.Fatal("unexpected empty buffer")
		}

		if got != want {
			t.Errorf("expected %d, got %d", want, got)
		}
	}
}

func TestClear(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	buffer.Push(10)
	buffer.Push(20)
	buffer.Push(30)

	buffer.Clear()

	if !buffer.IsEmpty() {
		t.Error("expected buffer to be empty")
	}

	if buffer.Len() != 0 {
		t.Errorf("expected length 0, got %d", buffer.Len())
	}

	if buffer.Cap() != 3 {
		t.Errorf("expected capacity to remain 3, got %d", buffer.Cap())
	}

	_, ok := buffer.Pop()

	if ok {
		t.Error("expected Pop to fail after Clear")
	}
}

func TestIsFull(t *testing.T) {
	buffer, _ := NewRingBuffer[int](2)

	if buffer.IsFull() {
		t.Error("new buffer should not be full")
	}

	buffer.Push(10)

	if buffer.IsFull() {
		t.Error("buffer should not be full yet")
	}

	buffer.Push(20)

	if !buffer.IsFull() {
		t.Error("expected buffer to be full")
	}

	buffer.Pop()

	if buffer.IsFull() {
		t.Error("buffer should not be full after Pop")
	}
}

func TestRingBufferGenericTypes(t *testing.T) {
	type TestMessage struct {
		ID   int
		Text string
	}

	buffer, err := NewRingBuffer[TestMessage](2)
	if err != nil {
		t.Fatal(err)
	}

	want := TestMessage{
		ID:   1,
		Text: "hello",
	}

	buffer.Push(want)

	got, ok := buffer.Pop()
	if !ok {
		t.Fatal("expected message")
	}

	if got != want {
		t.Errorf("expected %+v, got %+v", want, got)
	}
}

func TestPushReturnsNoOverwrite(t *testing.T) {
	buffer, _ := NewRingBuffer[int](3)

	overwritten, dropped := buffer.Push(10)

	if dropped {
		t.Error("unexpected overwrite")
	}

	if overwritten != 0 {
		t.Errorf("expected zero value, got %d", overwritten)
	}
}
