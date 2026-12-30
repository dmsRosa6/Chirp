package broker

// Subscriber receives published messages. The broker knows nothing else
// about a connection.
type Subscriber interface {
	// ID must come from Broker.NextID.
	ID() uint64
	// Deliver must not block.
	Deliver(subID string, msg Message)
}

// NextID returns a new subscriber id.
func (b *Broker) NextID() uint64 { return b.nextID.Add(1) }

// Register must be called before a subscriber can subscribe.
func (b *Broker) Register(s Subscriber) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.subscribers[s.ID()] = make(map[string]*Subscription)
}

// Detach removes the subscriber and all of its subscriptions. It is safe to
// call more than once.
func (b *Broker) Detach(s Subscriber) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, sub := range b.subscribers[s.ID()] {
		b.removeLocked(sub)
	}
	delete(b.subscribers, s.ID())
}
