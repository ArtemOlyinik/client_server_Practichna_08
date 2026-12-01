package model

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestNewFillsRequiredFields(t *testing.T) {
	task := New("keynote.mp4", "1080p")

	if task.ID == "" {
		t.Fatal("New must generate an ID")
	}
	if task.Filename != "keynote.mp4" || task.Resolution != "1080p" {
		t.Fatalf("unexpected task fields: %+v", task)
	}
	if task.CreatedAt.IsZero() {
		t.Fatal("New must set CreatedAt")
	}
	if err := task.Validate(); err != nil {
		t.Fatalf("new task must be valid, got %v", err)
	}
}

func TestNewGeneratesUniqueIDs(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := New("clip.mp4", "720p").ID
		if seen[id] {
			t.Fatalf("duplicate ID %q", id)
		}
		seen[id] = true
	}
}

func TestValidate(t *testing.T) {
	valid := New("clip.mp4", "720p")

	tests := []struct {
		name string
		task VideoTask
		want error
	}{
		{"valid", valid, nil},
		{"empty id", VideoTask{Filename: "a.mp4", Resolution: "720p", CreatedAt: time.Now()}, ErrEmptyID},
		{"empty filename", VideoTask{ID: "1", Resolution: "720p", CreatedAt: time.Now()}, ErrEmptyFilename},
		{"zero created_at", VideoTask{ID: "1", Filename: "a.mp4", Resolution: "720p"}, ErrCreatedAtNotSet},
		{"unsupported resolution", VideoTask{ID: "1", Filename: "a.mp4", Resolution: "8K", CreatedAt: time.Now()}, ErrUnsupportedResolution},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.task.Validate()
			if tc.want == nil {
				if err != nil {
					t.Fatalf("want nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestJSONRoundTrip(t *testing.T) {
	task := New("interview.mkv", "2160p")

	body, err := json.Marshal(task)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded VideoTask
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.ID != task.ID || decoded.Filename != task.Filename || decoded.Resolution != task.Resolution {
		t.Fatalf("round trip mismatch: %+v != %+v", decoded, task)
	}
	if !decoded.CreatedAt.Equal(task.CreatedAt) {
		t.Fatalf("created_at mismatch: %v != %v", decoded.CreatedAt, task.CreatedAt)
	}
}

func TestIsSupportedResolution(t *testing.T) {
	for _, res := range SupportedResolutions {
		if !IsSupportedResolution(res) {
			t.Fatalf("%q must be supported", res)
		}
	}
	for _, res := range []string{"", "8K", "1080", "1080P"} {
		if IsSupportedResolution(res) {
			t.Fatalf("%q must not be supported", res)
		}
	}
}
