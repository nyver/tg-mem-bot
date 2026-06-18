package publisher

import "testing"

func TestCommandReply(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "start", text: "/start", want: true},
		{name: "help with bot suffix", text: "/help@MemBot", want: true},
		{name: "new", text: "/new", want: true},
		{name: "unknown", text: "/publish", want: false},
		{name: "empty", text: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := parseCommand(tt.text)
			if ok != tt.want {
				t.Fatalf("ok = %v, want %v", ok, tt.want)
			}
		})
	}
}
