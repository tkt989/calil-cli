package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"calil-cli/internal/calil"
	"calil-cli/internal/config"
)

type sampleAPI struct {}
func (sampleAPI) Libraries(_ context.Context,_ calil.LibraryQuery) ([]calil.Library,error) {
	return []calil.Library{{SystemID:"Test_City",LibKey:"本館",Formal:"テスト図書館"}},nil
}
func (sampleAPI) Search(_ context.Context,_ string,_ []string) (calil.SearchResponse,error) {
	return calil.SearchResponse{Books:map[string]map[string]calil.SystemResult{
		"9784101010014":{"Test_City":{Status:"OK",LibKey:map[string]string{"本館":"貸出可"}}},
	}},nil
}

func TestParseSearch(t *testing.T) {
	for _, args := range [][]string{
		{"search","9784101010014","--pref","長崎県"},
		{"search","--pref","長崎県","9784101010014"},
	} {
		o,err := parse(args,io.Discard)
		if err != nil || o.isbn != "9784101010014" {
			t.Fatalf("args=%v o=%v err=%v",args,o,err)
		}
	}
}

func TestRegionSearchJSON(t *testing.T) {
	o,err := parse([]string{"search","9784101010014","--pref","長崎県","--city","諫早市"},io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := execute(context.Background(),o,sampleAPI{},&out,io.Discard); code != 0 {
		t.Fatal("unexpected exit code",code)
	}
	var result searchOutput
	if err := json.Unmarshal(out.Bytes(),&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 1 || result.Results[0].Name != "テスト図書館" || !strings.HasPrefix(result.Results[0].URL,"https://calil.jp/") {
		t.Fatalf("result=%+v",result)
	}
}

func TestNoHoldingsVsFailure(t *testing.T) {
	response := calil.SearchResponse{Books:map[string]map[string]calil.SystemResult{
		"9784101010014":{"Test_City":{Status:"Cache",LibKey:map[string]string{}}},
	}}
	out,err := resultRows(response,"9784101010014",[]string{"Test_City","Other"},nil)
	if err != nil || len(out.Results) != 1 || out.Results[0].Status != "所蔵情報なし" || len(out.FailedSystems) != 1 || out.FailedSystems[0] != "Other" {
		t.Fatalf("out=%+v err=%v",out,err)
	}
}

func TestMissingKey(t *testing.T) {
	var stderr bytes.Buffer
	store := config.New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
	code := run(context.Background(), []string{"libraries", "--pref", "長崎県"}, nil, io.Discard, &stderr, func(string) string { return "" }, func() (config.Store, error) { return store, nil }, nil)
	if code != 1 || !strings.Contains(stderr.String(),"CALIL_API_KEY") {
		t.Fatalf("code=%d stderr=%s",code,stderr.String())
	}
}

func TestSelectedFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		key  string
		want string
	}{
		{"libraries", []string{"libraries", "--pref", "長崎県", "--fields", "name, address"}, "", `[{"address":"","name":"テスト図書館"}]`},
		{"search", []string{"search", "9784101010014", "--pref", "長崎県", "--fields", "status,reserve_url"}, "results", `[{"status":"貸出可"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, err := parse(tc.args, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if code := execute(context.Background(), o, sampleAPI{}, &out, io.Discard); code != 0 {
				t.Fatalf("exit code = %d", code)
			}
			payload := out.Bytes()
			var result map[string]json.RawMessage
			if tc.key != "" {
				if err := json.Unmarshal(payload, &result); err != nil {
					t.Fatal(err)
				}
				payload = result[tc.key]
			}
			var rows bytes.Buffer
			if err := json.Compact(&rows, payload); err != nil {
				t.Fatal(err)
			}
			if rows.String() != tc.want {
				t.Fatalf("got %s, want %s", rows.String(), tc.want)
			}
			if tc.name == "search" && (string(result["isbn"]) != `"9784101010014"` || string(result["failed_systems"]) != "[]") {
				t.Fatalf("search metadata missing: %s", out.String())
			}
		})
	}
}

func TestInvalidSelectedFields(t *testing.T) {
	for _, fields := range []string{"", "name,", "status"} {
		code := Run(context.Background(), []string{"libraries", "--pref", "長崎県", "--fields", fields}, nil, io.Discard, io.Discard, func(string) string {
			t.Fatal("field validation must run before reading the API key")
			return ""
		})
		if code != 2 {
			t.Fatalf("--fields %q returned %d, want 2", fields, code)
		}
	}
}

func TestLibrariesJSONArray(t *testing.T) {
	for _, tc := range []struct {
		name string
		api  API
		want int
	}{
		{"one library", sampleAPI{}, 1},
		{"empty list", emptyLibrariesAPI{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			o := options{command: "libraries", pref: "東京都"}
			if code := execute(context.Background(), o, tc.api, &out, io.Discard); code != 0 {
				t.Fatalf("exit code = %d", code)
			}
			var rows []libraryRow
			if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			if rows == nil || len(rows) != tc.want {
				t.Fatalf("unexpected array: %s", out.String())
			}
			if tc.want == 1 && (rows[0].SystemID != "Test_City" || rows[0].URL == "") {
				t.Fatalf("unexpected library: %+v", rows[0])
			}
		})
	}
}

type emptyLibrariesAPI struct{ sampleAPI }

func (emptyLibrariesAPI) Libraries(context.Context, calil.LibraryQuery) ([]calil.Library, error) {
	return []calil.Library{}, nil
}
