package internal

import "testing"

func TestUnwrapKeys(t *testing.T) {
	type args struct {
		scheme    string
		directory bool
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "",
			args: args{
				scheme: "%n - %t - %di",
			},
			want:    "%(TRACKNUMBER)s - %(TITLE)s - %(DISCNUMBER)s",
			wantErr: false,
		},
		{
			name: "two-letter abbreviations are not shadowed",
			args: args{
				scheme:    "%aa - %a - %b - %nt",
				directory: true,
			},
			want:    "%(ALBUMARTIST)s - %(ARTIST)s - %(ALBUM)s - %(TRACKTOTAL)s",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := UnwrapKeys(tt.args.scheme, tt.args.directory)
			if (err != nil) != tt.wantErr {
				t.Errorf("UnwrapKeys() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("UnwrapKeys() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_applyMetadataToScheme(t *testing.T) {
	type args struct {
		scheme   string
		metadata map[string]string
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "",
			args: args{
				scheme: "%(TRACK)s - %(ARTIST)s",
				metadata: map[string]string{
					"ARTIST": "bar",
					"TRACK":  "05",
				},
			},
			want:    "05 - bar",
			wantErr: false,
		},
		{
			name: "",
			args: args{
				scheme: "%(UNKNOWN)s - %(ARTIST)s",
				metadata: map[string]string{
					"ARTIST": "bar",
					"TRACK":  "05",
				},
			},
			want:    "",
			wantErr: true,
		},
		{
			name: "missing disc number is dropped",
			args: args{
				scheme:   "%(ARTIST)s%(DISCNUMBER)s",
				metadata: map[string]string{"ARTIST": "bar"},
			},
			want:    "bar",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ApplyMetadataToScheme(tt.args.scheme, tt.args.metadata)
			if (err != nil) != tt.wantErr {
				t.Errorf("ApplyMetadataToScheme() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ApplyMetadataToScheme() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_UnwrapKeys(t *testing.T) {
	type args struct {
		scheme    string
		directory bool
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "valid tags",
			args: args{
				scheme: "%n - %t",
			},
			want:    "%(TRACKNUMBER)s - %(TITLE)s",
			wantErr: false,
		},
		{
			name: "unknown tag",
			args: args{
				scheme: "%zz",
			},
			want:    "",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := UnwrapKeys(tt.args.scheme, tt.args.directory)
			if (err != nil) != tt.wantErr {
				t.Errorf("UnwrapKeys() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("UnwrapKeys() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_HasSufficientMetadata(t *testing.T) {
	type args struct {
		metadata map[string]string
		scheme   string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "happy path",
			args: args{
				metadata: map[string]string{
					"TRACKNUMBER": "05",
					"TITLE":       "Five",
				},
				scheme: "%(TRACKNUMBER)s - %(TITLE)s",
			},
			wantErr: false,
		},
		{
			name: "missing metadata",
			args: args{
				metadata: map[string]string{
					"TRACKNUMBER": "05",
					"TITLE":       "Five",
				},
				scheme: "%(TRACKNUMBER)s - %(ARTIST) - %(TITLE)s",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := HasSufficientMetadata(tt.args.metadata, tt.args.scheme); (err != nil) != tt.wantErr {
				t.Errorf("HasSufficientMetadata() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
