package database

import (
	"context"
	"testing"
	"time"
)

func TestListFiltered(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()
	baseTime := time.Now().UTC()

	firstID, err := repository.Save(
		ctx,
		Message{
			Content:   "First message",
			CreatedAt: baseTime,
		},
		[]Delivery{
			{
				Destination: "telegram-dev",
				Platform:    "telegram",
				Status:      StatusSuccess,
			},
			{
				Destination: "discord-dev",
				Platform:    "discord",
				Status:      StatusFailed,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	secondID, err := repository.Save(
		ctx,
		Message{
			Content:   "Second message",
			CreatedAt: baseTime.Add(time.Second),
		},
		[]Delivery{
			{
				Destination: "telegram-alerts",
				Platform:    "telegram",
				Status:      StatusFailed,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		filter HistoryFilter
		want   []int64
	}{
		{
			name:   "all messages",
			filter: HistoryFilter{Limit: 10},
			want:   []int64{secondID, firstID},
		},
		{
			name: "filter by platform",
			filter: HistoryFilter{
				Limit:    10,
				Platform: "discord",
			},
			want: []int64{firstID},
		},
		{
			name: "filter by destination",
			filter: HistoryFilter{
				Limit:       10,
				Destination: "telegram-alerts",
			},
			want: []int64{secondID},
		},
		{
			name: "filter by status",
			filter: HistoryFilter{
				Limit:  10,
				Status: StatusSuccess,
			},
			want: []int64{firstID},
		},
		{
			name: "combined filters",
			filter: HistoryFilter{
				Limit:    10,
				Platform: "telegram",
				Status:   StatusFailed,
			},
			want: []int64{secondID},
		},
		{
			name: "combined destination and status",
			filter: HistoryFilter{
				Limit:       10,
				Destination: "telegram-dev",
				Status:      StatusFailed,
			},
			want: nil,
		},
		{
			name:   "limit results",
			filter: HistoryFilter{Limit: 1},
			want:   []int64{secondID},
		},
		{
			name: "no matching results",
			filter: HistoryFilter{
				Limit:    10,
				Platform: "slack",
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := repository.ListFiltered(
				ctx,
				tt.filter,
			)
			if err != nil {
				t.Fatal(err)
			}

			if len(entries) != len(tt.want) {
				t.Fatalf(
					"got %d entries, want %d",
					len(entries),
					len(tt.want),
				)
			}

			for i, entry := range entries {
				if entry.Message.ID != tt.want[i] {
					t.Errorf(
						"got message ID %d, want %d",
						entry.Message.ID,
						tt.want[i],
					)
				}
			}
		})
	}
}

func TestListFilteredIncludesAllDeliveries(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()

	_, err := repository.Save(
		ctx,
		Message{Content: "Complete delivery report"},
		testDeliveries(),
	)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := repository.ListFiltered(
		ctx,
		HistoryFilter{
			Limit:    10,
			Platform: "telegram",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}

	if len(entries[0].Deliveries) != 2 {
		t.Error("expected all delivery results")
	}
}

func TestListFilteredInvalidLimit(t *testing.T) {
	_, repository := newTestRepository(t)

	_, err := repository.ListFiltered(
		context.Background(),
		HistoryFilter{Limit: 0},
	)

	if err == nil {
		t.Fatal("expected an invalid limit error")
	}
}

func TestListFilteredInvalidStatus(t *testing.T) {
	_, repository := newTestRepository(t)

	_, err := repository.ListFiltered(
		context.Background(),
		HistoryFilter{
			Limit:  10,
			Status: DeliveryStatus("invalid"),
		},
	)

	if err == nil {
		t.Fatal("expected an invalid status error")
	}
}

func TestListFilteredParameterizedQuery(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()

	_, err := repository.Save(
		ctx,
		Message{Content: "Parameterized filter test"},
		testDeliveries(),
	)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := repository.ListFiltered(
		ctx,
		HistoryFilter{
			Limit:       10,
			Destination: "' OR 1=1 --",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Error("unexpected results for malicious filter value")
	}
}
