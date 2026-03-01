package main

import "testing"

func TestValidateFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		wantErr  bool
	}{
		{name: "simple file", filename: "app.exe", wantErr: false},
		{name: "nested file", filename: "a/b/app.exe", wantErr: false},
		{name: "traversal", filename: "../secret.txt", wantErr: true},
		{name: "absolute", filename: "C:\\Windows\\win.ini", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFilename(tt.filename, ".")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateFilename(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
		})
	}
}
