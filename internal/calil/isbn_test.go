package calil

import (
	"net/url"
	"testing"
)

func TestNormalizeISBN(t *testing.T) {
	for in, want := range map[string]string{
		"978-4-10-101001-4":"9784101010014",
		"4101010013":"4101010013",
		"0-8044-2957-x":"080442957X",
	} {
		got,err := NormalizeISBN(in)
		if err != nil || got != want {
			t.Errorf("%s: got %s, err %v",in,got,err)
		}
	}
	for _, in := range []string{"123","9784101010015","hello","４１０１０１００１３"} {
		if _,err := NormalizeISBN(in); err == nil {
			t.Errorf("accepted %s",in)
		}
	}
}

func TestISBN13(t *testing.T) {
	got,err := ISBN13("4101010013")
	if err != nil || got != "9784101010014" {
		t.Fatalf("got %s, err=%v",got,err)
	}
}

func TestLibraryLink(t *testing.T) {
	u,err := url.Parse(LibraryLink("Test_City","本館 & 東"))
	if err != nil || u.Host != "calil.jp" || u.Query().Get("k") != "本館 & 東" || u.Query().Get("s") != "Test_City" {
		t.Fatalf("unexpected link %v",u)
	}
}
