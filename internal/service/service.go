package service

import (
	"fmt"
	"strings"

	"messengerhub/internal/messenger"
)

// MessengerService handles message delivery.
type MessengerService struct {
	client messenger.Messenger
}

// NewMessengerService creates a service with the given messenger client.
func NewMessengerService(client messenger.Messenger) *MessengerService {
	return &MessengerService{
		client: client,
	}
}

// Send delivers a message through the configured messenger client.
func (s *MessengerService) Send(message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("message cannot be empty")
	}

	if s.client == nil {
		return fmt.Errorf("messenger client is not configured")
	}

	if err := s.client.Send(message); err != nil {
		return fmt.Errorf("message delivery failed: %w", err)
	}

	return nil
}
