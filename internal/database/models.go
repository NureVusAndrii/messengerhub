package database

import "time"

// DeliveryStatus represents the outcome of a delivery attempt.
type DeliveryStatus string

const (
	StatusSuccess DeliveryStatus = "success"
	StatusFailed  DeliveryStatus = "failed"
)

// Message represents a stored outgoing message.
type Message struct {
	ID        int64
	Content   string
	CreatedAt time.Time
}

// Delivery represents a stored message delivery attempt.
type Delivery struct {
	ID           int64
	MessageID    int64
	Destination  string
	Platform     string
	Status       DeliveryStatus
	ErrorKind    string
	ErrorMessage string
	StatusCode   int
	Duration     time.Duration
	CreatedAt    time.Time
}

// HistoryEntry contains a message and its delivery results.
type HistoryEntry struct {
	Message    Message
	Deliveries []Delivery
}
