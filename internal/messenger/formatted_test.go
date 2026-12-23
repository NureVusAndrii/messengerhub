package messenger

import (
	"errors"
	"testing"

	"messengerhub/internal/formatter"
)

type formattingMock struct {
	message string
	format  formatter.Format
	err     error
}

func (m *formattingMock) Send(message string) error {
	return m.SendFormatted(message, formatter.Plain)
}

func (m *formattingMock) SendFormatted(
	message string,
	format formatter.Format,
) error {
	m.message = message
	m.format = format

	return m.err
}

type plainOnlyMock struct{}

func (m *plainOnlyMock) Send(message string) error {
	return nil
}

func TestWithFormatPlain(t *testing.T) {
	client := &formattingMock{}

	wrapped, err := WithFormat(client, formatter.Plain)
	if err != nil {
		t.Fatal(err)
	}

	if wrapped != client {
		t.Error("plain format must preserve the original client")
	}

	if err := wrapped.Send("Hello"); err != nil {
		t.Fatal(err)
	}

	if client.message != "Hello" {
		t.Error("unexpected message")
	}

	if client.format != formatter.Plain {
		t.Error("expected plain format")
	}
}

func TestWithFormatMarkdown(t *testing.T) {
	client := &formattingMock{}

	wrapped, err := WithFormat(client, formatter.Markdown)
	if err != nil {
		t.Fatal(err)
	}

	const message = "**Build successful**"

	if err := wrapped.Send(message); err != nil {
		t.Fatal(err)
	}

	if client.message != message {
		t.Error("unexpected message")
	}

	if client.format != formatter.Markdown {
		t.Error("expected Markdown format")
	}
}

func TestWithFormatUnsupportedClient(t *testing.T) {
	client := &plainOnlyMock{}

	wrapped, err := WithFormat(client, formatter.Markdown)

	if err == nil {
		t.Fatal("expected a configuration error")
	}

	if wrapped != nil {
		t.Error("expected a nil client")
	}
}

func TestWithFormatInvalidFormat(t *testing.T) {
	client := &formattingMock{}

	_, err := WithFormat(
		client,
		formatter.Format("invalid"),
	)

	if err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestFormattedClientDeliveryError(t *testing.T) {
	expectedErr := errors.New("delivery failed")

	client := &formattingMock{
		err: expectedErr,
	}

	wrapped, err := WithFormat(client, formatter.Markdown)
	if err != nil {
		t.Fatal(err)
	}

	err = wrapped.Send("**Hello**")

	if !errors.Is(err, expectedErr) {
		t.Error("expected the original delivery error")
	}
}
