package rename

import "testing"

func Test_planRenameDir(t *testing.T) {
	scheme := "%(ARTIST)s - %(DATE)s - %(ALBUM)s"
	tests := []struct {
		name    string
		dirname string
		meta    map[string]string
		want    string
		wantOk  bool
	}{
		{"simple", "Artist/old", map[string]string{"ARTIST": "A", "DATE": "2000", "ALBUM": "B"}, "Artist/A - 2000 - B", true},
		{"slash in value", "old", map[string]string{"ARTIST": "AC/DC", "DATE": "1980", "ALBUM": "Back in Black"}, "ACDC - 1980 - Back in Black", true},
		{"root is never moved", ".", map[string]string{"ARTIST": "A", "DATE": "2000", "ALBUM": "B"}, "", false},
		{"single disc gets no disc dir", "old", map[string]string{"ARTIST": "A", "DATE": "2000", "ALBUM": "B", "DISCNUMBER": "1", "DISCTOTAL": "1"}, "A - 2000 - B", true},
		{"disc subdir", "old/CD2", map[string]string{"ARTIST": "A", "DATE": "2000", "ALBUM": "B", "DISCNUMBER": "2/2"}, "A - 2000 - B/Disc 2", true},
		{"unchanged", "A - 2000 - B", map[string]string{"ARTIST": "A", "DATE": "2000", "ALBUM": "B"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got, ok := planRenameDir(scheme, tt.dirname, tt.meta)
			if ok != tt.wantOk || got != tt.want {
				t.Errorf("planRenameDir() = %q, %v; want %q, %v", got, ok, tt.want, tt.wantOk)
			}
		})
	}
}

func Test_planRenameCover(t *testing.T) {
	old, newName, ok := planRenameCover("/nonexistent", []string{"Folder.JPG"}, "cover")
	if !ok || old != "Folder.JPG" || newName != "cover.jpg" {
		t.Errorf("got %q -> %q (%v)", old, newName, ok)
	}
	if _, _, ok := planRenameCover("/nonexistent", []string{"cover.jpg"}, "cover"); ok {
		t.Errorf("expected no rename for already named cover")
	}
}
