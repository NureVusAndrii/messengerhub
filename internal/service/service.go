package service

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"messengerhub/internal/messenger"
)

// ClientFactory creates a messenger client for a platform.
type ClientFactory func(platform string) (messenger.Messenger, error)

// DeliveryResult represents a single message delivery attempt.
type DeliveryResult struct {
	Platform string
	Error    error
	Duration time.Duration
}

// IsSuccess reports whether the message was delivered successfully.
func (r DeliveryResult) IsSuccess() bool {
	return r.Error == nil
}

// DeliveryReport contains the results of all delivery attempts.
type DeliveryReport struct {
	Results  []DeliveryResult
	Duration time.Duration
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

// indexedResult associates a delivery result with its original position.
type indexedResult struct {
	index  int
	result DeliveryResult
}

// MessengerService handles concurrent message delivery.
type MessengerService struct {
	createClient ClientFactory
}

// NewMessengerService creates a service with the given client factory.
// The client factory must be safe for concurrent use.
func NewMessengerService(createClient ClientFactory) *MessengerService {
	return &MessengerService{
		createClient: createClient,
	}
}

// Send concurrently delivers a message to the selected platforms.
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

	startedAt := time.Now()

	report := DeliveryReport{
		Results: make([]DeliveryResult, len(platforms)),
	}

	results := make(chan indexedResult, len(platforms))

	var wg sync.WaitGroup

	for index, platform := range platforms {
		wg.Add(1)

		go func(index int, platform string) {
			defer wg.Done()

			result := s.sendToPlatform(platform, message)

			results <- indexedResult{
				index:  index,
				result: result,
			}
		}(index, platform)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	for item := range results {
		report.Results[item.index] = item.result
	}

	report.Duration = time.Since(startedAt)

	return report, nil
}

// sendToPlatform delivers a message to a single platform.
func (s *MessengerService) sendToPlatform(
	platform string,
	message string,
) (result DeliveryResult) {
	startedAt := time.Now()

	result.Platform = platform

	defer func() {
		result.Duration = time.Since(startedAt)
	}()

	client, err := s.createClient(platform)
	if err != nil {
		var deliveryError *messenger.DeliveryError

		if errors.As(err, &deliveryError) {
			result.Error = deliveryError
		} else {
			result.Error = messenger.NewDeliveryError(
				platform,
				messenger.ErrorConfiguration,
				0,
				"client initialization failed",
			)
		}

		return result
	}

	if client == nil {
		result.Error = messenger.NewDeliveryError(
			platform,
			messenger.ErrorConfiguration,
			0,
			"messenger client is not configured",
		)

		return result
	}

	if err := client.Send(message); err != nil {
		var deliveryError *messenger.DeliveryError

		if errors.As(err, &deliveryError) {
			result.Error = deliveryError
		} else {
			result.Error = messenger.NewDeliveryError(
				platform,
				messenger.ErrorUnknown,
				0,
				"unexpected message delivery error",
			)
		}
	}

	return result
}
