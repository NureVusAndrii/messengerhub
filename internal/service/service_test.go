package service

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"messengerhub/internal/messenger"
)

// mockMessenger implements the Messenger interface for testing.
type mockMessenger struct {
	sendFunc func(message string) error
}

// Send delegates message delivery to the configured test function.
func (m *mockMessenger) Send(message string) error {
	return m.sendFunc(message)
}

func TestSendConcurrentDelivery(t *testing.T) {
	platforms := []string{
		"telegram",
		"discord",
		"slack",
	}

	started := make(chan string, len(platforms))
	release := make(chan struct{})
	finished := make(chan struct{})

	var report DeliveryReport
	var sendErr error

	factory := func(platform string) (messenger.Messenger, error) {
		return &mockMessenger{
			sendFunc: func(message string) error {
				started <- platform
				<-release
				return nil
			},
		}, nil
	}

	messageService := NewMessengerService(factory)

	go func() {
		defer close(finished)

		report, sendErr = messageService.Send(
			platforms,
			"Concurrent delivery test",
		)
	}()

	defer func() {
		close(release)

		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("delivery did not finish")
		}
	}()

	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()

	seen := make(map[string]bool)

	for range platforms {
		select {
		case platform := <-started:
			seen[platform] = true

		case <-timeout.C:
			t.Fatal("deliveries did not start concurrently")
		}
	}

	for _, platform := range platforms {
		if !seen[platform] {
			t.Errorf("delivery did not start for %s", platform)
		}
	}

	// All deliveries have started but remain blocked.
	// Release them before inspecting the final report.
	t.Cleanup(func() {
		if sendErr != nil {
			t.Fatalf("unexpected error: %v", sendErr)
		}

		if report.SuccessCount() != len(platforms) {
			t.Errorf(
				"got %d successful deliveries, want %d",
				report.SuccessCount(),
				len(platforms),
			)
		}
	})
}

func TestSendPreservesPlatformOrder(t *testing.T) {
	platforms := []string{
		"telegram",
		"discord",
		"slack",
	}

	delays := map[string]time.Duration{
		"telegram": 50 * time.Millisecond,
		"discord":  30 * time.Millisecond,
		"slack":    10 * time.Millisecond,
	}

	factory := func(platform string) (messenger.Messenger, error) {
		return &mockMessenger{
			sendFunc: func(message string) error {
				time.Sleep(delays[platform])
				return nil
			},
		}, nil
	}

	messageService := NewMessengerService(factory)

	report, err := messageService.Send(platforms, "Order test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	actual := make([]string, 0, len(report.Results))

	for _, result := range report.Results {
		actual = append(actual, result.Platform)
	}

	if !reflect.DeepEqual(actual, platforms) {
		t.Errorf("got %v, want %v", actual, platforms)
	}
}

func TestSendPartialFailure(t *testing.T) {
	factory := func(platform string) (messenger.Messenger, error) {
		return &mockMessenger{
			sendFunc: func(message string) error {
				if platform == "discord" {
					return messenger.NewDeliveryError(
						platform,
						messenger.ErrorRateLimit,
						429,
						"API rate limit exceeded",
					)
				}

				return nil
			},
		}, nil
	}

	messageService := NewMessengerService(factory)

	report, err := messageService.Send(
		[]string{"telegram", "discord", "slack"},
		"Partial failure test",
	)
	if err != nil {
		t.Fatalf("unexpected service error: %v", err)
	}

	if report.SuccessCount() != 2 {
		t.Errorf(
			"got %d successful deliveries, want 2",
			report.SuccessCount(),
		)
	}

	if report.FailureCount() != 1 {
		t.Errorf(
			"got %d failed deliveries, want 1",
			report.FailureCount(),
		)
	}

	if !report.HasFailures() {
		t.Error("expected delivery report to contain failures")
	}

	var deliveryError *messenger.DeliveryError

	if !errors.As(report.Results[1].Error, &deliveryError) {
		t.Fatal("expected a structured delivery error")
	}

	if deliveryError.Kind != messenger.ErrorRateLimit {
		t.Errorf("unexpected error kind: %s", deliveryError.Kind)
	}
}

func TestSendFactoryFailure(t *testing.T) {
	factory := func(platform string) (messenger.Messenger, error) {
		return nil, errors.New("missing credentials")
	}

	messageService := NewMessengerService(factory)

	report, err := messageService.Send(
		[]string{"telegram"},
		"Factory failure test",
	)
	if err != nil {
		t.Fatalf("unexpected service error: %v", err)
	}

	if report.FailureCount() != 1 {
		t.Fatal("expected one failed delivery")
	}

	var deliveryError *messenger.DeliveryError

	if !errors.As(report.Results[0].Error, &deliveryError) {
		t.Fatal("expected a structured delivery error")
	}

	if deliveryError.Kind != messenger.ErrorConfiguration {
		t.Errorf("unexpected error kind: %s", deliveryError.Kind)
	}
}

func TestSendValidation(t *testing.T) {
	messageService := NewMessengerService(
		func(platform string) (messenger.Messenger, error) {
			t.Error("factory should not be called for invalid input")
			return nil, nil
		},
	)

	tests := []struct {
		name      string
		platforms []string
		message   string
	}{
		{
			name:      "empty message",
			platforms: []string{"telegram"},
			message:   "",
		},
		{
			name:      "whitespace message",
			platforms: []string{"telegram"},
			message:   "   ",
		},
		{
			name:      "empty platform list",
			platforms: nil,
			message:   "Hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := messageService.Send(
				tt.platforms,
				tt.message,
			)

			if err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
