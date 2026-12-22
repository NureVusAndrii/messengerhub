package messenger

import (
	"errors"
	"fmt"
	"net"
	"time"
)

// ErrorKind represents a category of delivery errors.
type ErrorKind string

const (
	ErrorConfiguration   ErrorKind = "configuration"
	ErrorValidation      ErrorKind = "validation"
	ErrorNetwork         ErrorKind = "network"
	ErrorTimeout         ErrorKind = "timeout"
	ErrorAuthentication  ErrorKind = "authentication"
	ErrorPermission      ErrorKind = "permission"
	ErrorNotFound        ErrorKind = "not_found"
	ErrorRateLimit       ErrorKind = "rate_limit"
	ErrorServer          ErrorKind = "server"
	ErrorInvalidResponse ErrorKind = "invalid_response"
	ErrorUnknown         ErrorKind = "unknown"
)

// DeliveryError represents a structured message delivery error.
type DeliveryError struct {
	Platform   string
	Kind       ErrorKind
	StatusCode int
	Message    string
	RetryAfter time.Duration
}

// Error implements the standard error interface.
func (e *DeliveryError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf(
			"%s: %s (HTTP %d): %s",
			e.Platform,
			e.Kind,
			e.StatusCode,
			e.Message,
		)
	}

	return fmt.Sprintf(
		"%s: %s: %s",
		e.Platform,
		e.Kind,
		e.Message,
	)
}

// NewDeliveryError creates a structured delivery error.
func NewDeliveryError(
	platform string,
	kind ErrorKind,
	statusCode int,
	message string,
) *DeliveryError {
	return &DeliveryError{
		Platform:   platform,
		Kind:       kind,
		StatusCode: statusCode,
		Message:    message,
	}
}

// classifyHTTPStatus maps an HTTP status to an error category.
func classifyHTTPStatus(statusCode int) ErrorKind {
	switch statusCode {
	case 400, 413, 422:
		return ErrorValidation
	case 401:
		return ErrorAuthentication
	case 403:
		return ErrorPermission
	case 404, 410:
		return ErrorNotFound
	case 408, 504:
		return ErrorTimeout
	case 429:
		return ErrorRateLimit
	default:
		if statusCode >= 500 && statusCode <= 599 {
			return ErrorServer
		}

		return ErrorUnknown
	}
}

// classifyNetworkError converts a transport error into a safe error.
func classifyNetworkError(platform string, err error) *DeliveryError {
	var networkError net.Error

	if errors.As(err, &networkError) && networkError.Timeout() {
		return NewDeliveryError(
			platform,
			ErrorTimeout,
			0,
			"request timed out",
		)
	}

	return NewDeliveryError(
		platform,
		ErrorNetwork,
		0,
		"network request failed",
	)
}

// httpErrorMessage returns a safe description of an HTTP error.
func httpErrorMessage(kind ErrorKind) string {
	switch kind {
	case ErrorValidation:
		return "API rejected the request"
	case ErrorAuthentication:
		return "invalid or revoked credentials"
	case ErrorPermission:
		return "insufficient permissions"
	case ErrorNotFound:
		return "destination or webhook not found"
	case ErrorTimeout:
		return "request timed out"
	case ErrorRateLimit:
		return "API rate limit exceeded"
	case ErrorServer:
		return "remote server error"
	default:
		return "unexpected HTTP status"
	}
}
