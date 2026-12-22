package messenger

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const requestTimeout = 10 * time.Second
const maxResponseSize = 1024 * 1024

// newHTTPClient creates a shared HTTP client configuration.
func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}
}

// postJSON sends a JSON payload and reads the HTTP response.
func postJSON(
	platform string,
	client *http.Client,
	endpoint string,
	payload any,
) (int, http.Header, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, nil, NewDeliveryError(
			platform,
			ErrorValidation,
			0,
			"failed to encode request",
		)
	}

	request, err := http.NewRequest(
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return 0, nil, nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"failed to create HTTP request",
		)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return 0, nil, nil, classifyNetworkError(platform, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(
		io.LimitReader(response.Body, maxResponseSize+1),
	)
	if err != nil {
		deliveryError := classifyNetworkError(platform, err)
		deliveryError.StatusCode = response.StatusCode

		return response.StatusCode, response.Header, nil, deliveryError
	}

	if len(responseBody) > maxResponseSize {
		return response.StatusCode, response.Header, nil,
			NewDeliveryError(
				platform,
				ErrorInvalidResponse,
				response.StatusCode,
				"API response exceeds the allowed size",
			)
	}

	return response.StatusCode, response.Header, responseBody, nil
}

// parseRetryAfter parses an HTTP Retry-After header.
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)

	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds > 0 && seconds <= 9223372036 {
			return time.Duration(seconds) * time.Second
		}

		return 0
	}

	if retryTime, err := http.ParseTime(value); err == nil {
		duration := time.Until(retryTime)

		if duration > 0 {
			return duration
		}
	}

	return 0
}

// newHTTPError creates a structured error from an HTTP response.
func newHTTPError(
	platform string,
	statusCode int,
	headers http.Header,
) *DeliveryError {
	kind := classifyHTTPStatus(statusCode)

	deliveryError := NewDeliveryError(
		platform,
		kind,
		statusCode,
		httpErrorMessage(kind),
	)

	if kind == ErrorRateLimit {
		deliveryError.RetryAfter = parseRetryAfter(
			headers.Get("Retry-After"),
		)
	}

	return deliveryError
}
