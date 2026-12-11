package observability

import "sync/atomic"

// Counters stores process-local operational counters.
type Counters struct {
	eventsReceived     atomic.Uint64
	transfersAttempted atomic.Uint64
	transfersSucceeded atomic.Uint64
	transfersFailed    atomic.Uint64
	membershipAccepted atomic.Uint64
	membershipExpired  atomic.Uint64
}

type Snapshot struct {
	EventsReceived     uint64
	TransfersAttempted uint64
	TransfersSucceeded uint64
	TransfersFailed    uint64
	MembershipAccepted uint64
	MembershipExpired  uint64
}

func (c *Counters) EventReceived() {
	if c != nil {
		c.eventsReceived.Add(1)
	}
}

func (c *Counters) TransferFinished(err error) {
	if c == nil {
		return
	}

	c.transfersAttempted.Add(1)
	if err != nil {
		c.transfersFailed.Add(1)
		return
	}
	c.transfersSucceeded.Add(1)
}

func (c *Counters) MembershipAccepted() {
	if c != nil {
		c.membershipAccepted.Add(1)
	}
}

func (c *Counters) MembershipExpired(count int) {
	if c != nil && count > 0 {
		c.membershipExpired.Add(uint64(count))
	}
}

func (c *Counters) Snapshot() Snapshot {
	if c == nil {
		return Snapshot{}
	}

	return Snapshot{
		EventsReceived:     c.eventsReceived.Load(),
		TransfersAttempted: c.transfersAttempted.Load(),
		TransfersSucceeded: c.transfersSucceeded.Load(),
		TransfersFailed:    c.transfersFailed.Load(),
		MembershipAccepted: c.membershipAccepted.Load(),
		MembershipExpired:  c.membershipExpired.Load(),
	}
}
