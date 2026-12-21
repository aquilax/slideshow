package main

import "testing"

func TestSlideshowNavigationFromCurrent(t *testing.T) {
	tests := []struct {
		name     string
		noloop   bool
		current  string
		next     string
		previous string
	}{
		{
			name:     "moves between images",
			current:  "two.jpg",
			next:     "three.jpg",
			previous: "one.jpg",
		},
		{
			name:     "moves between images without looping",
			noloop:   true,
			current:  "two.jpg",
			next:     "three.jpg",
			previous: "one.jpg",
		},
		{
			name:     "starts at first image without a current path",
			current:  "",
			next:     "one.jpg",
			previous: "one.jpg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			show := &Slideshow{
				images: []string{"one.jpg", "two.jpg", "three.jpg"},
				noloop: tt.noloop,
			}

			if got := show.Next(tt.current); got != tt.next {
				t.Errorf("Next(%q) = %q, want %q", tt.current, got, tt.next)
			}
			if got := show.Previous(tt.current); got != tt.previous {
				t.Errorf("Previous(%q) = %q, want %q", tt.current, got, tt.previous)
			}
		})
	}
}

func TestSlideshowNavigationBoundaries(t *testing.T) {
	tests := []struct {
		name         string
		noloop       bool
		current      string
		wantNext     string
		wantPrevious string
	}{
		{
			name:         "wraps by default",
			current:      "three.jpg",
			wantNext:     "one.jpg",
			wantPrevious: "two.jpg",
		},
		{
			name:         "stops at last image with noloop",
			noloop:       true,
			current:      "three.jpg",
			wantNext:     "three.jpg",
			wantPrevious: "two.jpg",
		},
		{
			name:         "wraps backward by default",
			current:      "one.jpg",
			wantNext:     "two.jpg",
			wantPrevious: "three.jpg",
		},
		{
			name:         "stops at first image with noloop",
			noloop:       true,
			current:      "one.jpg",
			wantNext:     "two.jpg",
			wantPrevious: "one.jpg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			show := &Slideshow{
				images: []string{"one.jpg", "two.jpg", "three.jpg"},
				noloop: tt.noloop,
			}

			if got := show.Next(tt.current); got != tt.wantNext {
				t.Errorf("Next(%q) = %q, want %q", tt.current, got, tt.wantNext)
			}
			if got := show.Previous(tt.current); got != tt.wantPrevious {
				t.Errorf("Previous(%q) = %q, want %q", tt.current, got, tt.wantPrevious)
			}
		})
	}
}

func TestSlideshowNavigationEmpty(t *testing.T) {
	show := &Slideshow{}
	if got := show.Next(""); got != "" {
		t.Errorf("Next(\"\") = %q, want empty", got)
	}
	if got := show.Previous(""); got != "" {
		t.Errorf("Previous(\"\") = %q, want empty", got)
	}
}
