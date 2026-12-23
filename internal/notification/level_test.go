package notification

import "testing"

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input   string
		want    Level
		wantErr bool
	}{
		{"", None, false}, {"info", Info, false}, {"success", Success, false},
		{"warning", Warning, false}, {"error", Error, false},
		{" WARNING ", Warning, false}, {"critical", None, true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseLevel(tt.input)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("ParseLevel(%q) = %q, %v; want %q, error=%v", tt.input, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestApply(t *testing.T) {
	tests := []struct {
		level    Level
		markdown bool
		want     string
	}{
		{None, false, "Build"}, {None, true, "Build"},
		{Info, false, "ℹ️ [INFO]\n\nBuild"},
		{Success, false, "✅ [SUCCESS]\n\nBuild"},
		{Warning, false, "⚠️ [WARNING]\n\nBuild"},
		{Error, false, "❌ [ERROR]\n\nBuild"},
		{Success, true, "**✅ [SUCCESS]**\n\nBuild"},
	}
	for _, tt := range tests {
		if got := tt.level.Apply("Build", tt.markdown); got != tt.want {
			t.Errorf("Apply(%q, %v) = %q; want %q", tt.level, tt.markdown, got, tt.want)
		}
	}
}

func TestApplyPreservesMessage(t *testing.T) {
	const message = "**Build**\nVersion: `1.0.0` 🚀"
	want := "**✅ [SUCCESS]**\n\n" + message
	if got := Success.Apply(message, true); got != want {
		t.Errorf("got %q; want %q", got, want)
	}
}
