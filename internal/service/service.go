package service

import (
	"fmt"
	"strings"

	"messengerhub/internal/messenger"
)

// ClientFactory creates a messenger client for a platform.
type ClientFactory func(platform string) (messenger.Messenger, error)

// DeliveryResult represents a single message delivery attempt.
type DeliveryResult struct {
	Platform string
	Error    error
}

// IsSuccess reports whether the message was delivered successfully.
func (r DeliveryResult) IsSuccess() bool {
	return r.Error == nil
}

// DeliveryReport contains the results of all delivery attempts.
type DeliveryReport struct {
	Results []DeliveryResult
}

// SuccessCount returns the number of successful deliveries.
func (r DeliveryReport) SuccessCount() int {
	count := 0

	for _, result := range r.Results {
		if result.IsSuccess() {
			count++
		}
	}

	return count
}

// FailureCount returns the number of failed deliveries.
func (r DeliveryReport) FailureCount() int {
	return len(r.Results) - r.SuccessCount()
}

// HasFailures reports whether any delivery attempt has failed.
func (r DeliveryReport) HasFailures() bool {
	return r.FailureCount() > 0
}

// MessengerService handles message delivery across multiple platforms.
type MessengerService struct {
	createClient ClientFactory
}

// NewMessengerService creates a service with the given client factory.
func NewMessengerService(createClient ClientFactory) *MessengerService {
	return &MessengerService{
		createClient: createClient,
	}
}

// Send delivers a message to the selected platforms.
func (s *MessengerService) Send(
	platforms []string,
	message string,
) (DeliveryReport, error) {
	if strings.TrimSpace(message) == "" {
		return DeliveryReport{}, fmt.Errorf("message cannot be empty")
	}

	if len(platforms) == 0 {
		return DeliveryReport{}, fmt.Errorf("no target platforms specified")
	}

	if s.createClient == nil {
		return DeliveryReport{}, fmt.Errorf("client factory is not configured")
	}

	report := DeliveryReport{
		Results: make([]DeliveryResult, 0, len(platforms)),
	}

	for _, platform := range platforms {
		result := s.sendToPlatform(platform, message)
		report.Results = append(report.Results, result)
	}

	return report, nil
}

// sendToPlatform delivers a message to a single platform.
func (s *MessengerService) sendToPlatform(
	platform string,
	message string,
) DeliveryResult {
	result := DeliveryResult{
		Platform: platform,
	}

	client, err := s.createClient(platform)
	if err != nil {
		result.Error = fmt.Errorf(
			"client initialization failed: %w",
			err,
		)

		return result
	}

	if client == nil {
		result.Error = fmt.Errorf("messenger client is not configured")
		return result
	}

	if err := client.Send(message); err != nil {
		result.Error = fmt.Errorf(
			"message delivery failed: %w",
			err,
		)
	}

	return result
}
