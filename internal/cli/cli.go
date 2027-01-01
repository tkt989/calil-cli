// Package cli separates command parsing and output from the API client.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"calil-cli/internal/calil"
	"calil-cli/internal/config"
	"calil-cli/internal/quota"
)

const usage = `Usage:
  calil libraries --pref 東京都 [--city 千代田区]
  calil libraries --system SYSTEM_ID
  calil search ISBN --pref 東京都 [--city 千代田区]
  calil search ISBN --system SYSTEM_ID
  calil config set api-key
  calil config unset api-key
  calil config status

Options:
  --fields    出力する項目をカンマ区切りで指定
  --help      ヘルプ
  --version   バージョン
APIキーは calil config set api-key または環境変数 CALIL_API_KEY で設定してください。
`

type API interface {
	Libraries(context.Context, calil.LibraryQuery) ([]calil.Library, error)
	Search(context.Context, string, []string) (calil.SearchResponse, error)
}

type libraryRow struct {
	Name string `json:"name"`
	SystemID string `json:"systemid"`
	Address string `json:"address"`
	URL string `json:"url"`
}

type searchRow struct {
	Name string `json:"name"`
	SystemID string `json:"systemid"`
	Status string `json:"status"`
	URL string `json:"url,omitempty"`
	ReserveURL string `json:"reserve_url,omitempty"`
}

type searchOutput struct {
	ISBN string `json:"isbn"`
	Results []searchRow `json:"results"`
	FailedSystems []string `json:"failed_systems"`
}

type options struct {
	command, isbn, pref, city, system, geocode string
	limit int
	timeout time.Duration
	fields []string
}

const libraryFields = "name,systemid,address,url"
const searchFields = "name,systemid,status,url,reserve_url"

var systemPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	o.command = args[0]
	fs := flag.NewFlagSet(o.command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.pref, "pref", "", "都道府県")
	fs.StringVar(&o.city, "city", "", "市区町村（--pref と併用）")
	fs.StringVar(&o.system, "system", "", "図書館システムID")
	var fields, positional string
	allowedFields := libraryFields
	tail := args[1:]
	switch o.command {
	case "libraries":
		fs.StringVar(&o.geocode, "geocode", "", "経度,緯度")
		fs.IntVar(&o.limit, "limit", 0, "最大取得件数（省略でAPI既定）")
	case "search":
		allowedFields = searchFields
		fs.DurationVar(&o.timeout, "timeout", 90*time.Second, "検索タイムアウト（例: 90s）")
		// Accept the ISBN before the flags as well as after them.
		if len(tail) > 0 && !strings.HasPrefix(tail[0], "-") {
			positional = tail[0]
			tail = tail[1:]
		}
	default:
		return o, errors.New("unknown command")
	}
	fs.StringVar(&fields, "fields", allowedFields, "JSONの各行に出力する項目（カンマ区切り）")
	if err := fs.Parse(tail); err != nil {
		return o, err
	}
	var fieldsSpecified bool
	fs.Visit(func(f *flag.Flag) {
		fieldsSpecified = fieldsSpecified || f.Name == "fields"
	})
	if fieldsSpecified {
		o.fields = strings.Split(fields, ",")
		allowed := "," + allowedFields + ","
		for i, field := range o.fields {
			field = strings.TrimSpace(field)
			if field == "" || !strings.Contains(allowed, ","+field+",") {
				return o, fmt.Errorf("invalid --fields value %q. Allowed fields: %s", field, allowedFields)
			}
			o.fields[i] = field
		}
	}
	if fs.NArg() > 0 {
		if o.command != "search" || fs.NArg() != 1 || positional != "" {
			return o, errors.New("unexpected extra arguments")
		}
		positional = fs.Arg(0)
	}
	if o.city != "" && o.pref == "" {
		return o, errors.New("--city requires --pref")
	}
	if o.command == "libraries" {
		if o.pref == "" && o.system == "" && o.geocode == "" {
			return o, errors.New("specify at least one of --pref, --system, or --geocode")
		}
		if o.limit < 0 {
			return o, errors.New("--limit must be zero or greater")
		}
	} else {
		if positional == "" {
			return o, errors.New("specify exactly one ISBN")
		}
		var err error
		o.isbn, err = calil.NormalizeISBN(positional)
		if err != nil {
			return o, err
		}
		if (o.pref == "") == (o.system == "") {
			return o, errors.New("specify exactly one of --pref or --system")
		}
		if o.timeout <= 0 {
			return o, errors.New("--timeout must be a positive duration")
		}
	}
	return o, nil
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	return run(ctx, args, stdout, stderr, getenv, config.Default, readAPIKey, newAPI)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string, openStore func() (config.Store, error), readKey func() (string, error), makeAPI func(string) (API, error)) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if args[0] == "--version" {
		fmt.Fprintln(stdout, "calil-cli 0.1.0")
		return 0
	}
	if args[0] == "config" {
		return runConfig(ctx, args[1:], stdout, stderr, getenv, openStore, readKey)
	}
	o, err := parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 2
	}
	key, _, err := config.Resolve(getenv("CALIL_API_KEY"), openStore)
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if key == "" {
		fmt.Fprintln(stderr, "Error: run calil config set api-key or set the CALIL_API_KEY environment variable")
		return 1
	}
	api, err := makeAPI(key)
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	return execute(ctx, o, api, stdout, stderr)
}

func newAPI(key string) (API, error) {
	limiter, err := quota.New(key)
	if err != nil {
		return nil, err
	}
	return calil.New(key, limiter), nil
}

func execute(ctx context.Context, o options, api API, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if o.command == "libraries" {
		libraries, err := api.Libraries(ctx, calil.LibraryQuery{
			Pref:o.pref, City:o.city, SystemID:o.system, Geocode:o.geocode, Limit:o.limit,
		})
		if err != nil {
			return fail(err)
		}
		rows := make([]libraryRow, 0, len(libraries))
		for _, l := range libraries {
			rows = append(rows, libraryRow{
				Name:clean(first(l.Formal,l.Short,l.LibKey)), SystemID:clean(l.SystemID),
				Address:clean(l.Address), URL:calil.LibraryLink(l.SystemID,l.LibKey),
			})
		}
		var output any = rows
		if len(o.fields) > 0 {
			selected := make([]map[string]string, 0, len(rows))
			for _, row := range rows {
				selected = append(selected, selectFields(o.fields, map[string]string{
					"name": row.Name, "systemid": row.SystemID, "address": row.Address, "url": row.URL,
				}))
			}
			output = selected
		}
		if err := encode(stdout, output); err != nil {
			return fail(err)
		}
		return 0
	}
	var systems []string
	names := map[[2]string]string{}
	if o.pref != "" {
		libraries, err := api.Libraries(ctx, calil.LibraryQuery{Pref:o.pref,City:o.city})
		if err != nil {
			return fail(err)
		}
		for _, l := range libraries {
			systems = append(systems,l.SystemID)
			names[[2]string{l.SystemID,l.LibKey}] = first(l.Formal,l.Short,l.LibKey)
		}
	} else {
		systems = strings.Split(o.system,",")
	}
	systems = unique(systems)
	if len(systems) == 0 || len(systems) > calil.MaxSystems {
		return fail(errors.New("search requires 1 to 100 library systems. Narrow the search area"))
	}
	for _, id := range systems {
		if !systemPattern.MatchString(id) {
			return fail(errors.New("invalid library system ID format"))
		}
	}
	searchCtx,cancel := context.WithTimeout(ctx,o.timeout)
	defer cancel()
	result,err := api.Search(searchCtx,o.isbn,systems)
	if err != nil {
		if errors.Is(err,context.DeadlineExceeded) {
			return fail(errors.New("holdings search timed out"))
		}
		return fail(err)
	}
	output, err := resultRows(result,o.isbn,systems,names)
	if err != nil {
		return fail(err)
	}
	var value any = output
	if len(o.fields) > 0 {
		selected := make([]map[string]string, 0, len(output.Results))
		for _, row := range output.Results {
			properties := map[string]string{"name": row.Name, "systemid": row.SystemID, "status": row.Status}
			if row.URL != "" {
				properties["url"] = row.URL
			}
			if row.ReserveURL != "" {
				properties["reserve_url"] = row.ReserveURL
			}
			selected = append(selected, selectFields(o.fields, properties))
		}
		value = struct {
			ISBN          string              `json:"isbn"`
			Results       []map[string]string `json:"results"`
			FailedSystems []string            `json:"failed_systems"`
		}{output.ISBN, selected, output.FailedSystems}
	}
	if err := encode(stdout, value); err != nil {
		return fail(err)
	}
	if len(output.FailedSystems) > 0 {
		return 1
	}
	return 0
}

func selectFields(fields []string, properties map[string]string) map[string]string {
	selected := make(map[string]string, len(fields))
	for _, field := range fields {
		if value, ok := properties[field]; ok {
			selected[field] = value
		}
	}
	return selected
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			out = append(out,s)
			seen[s] = true
		}
	}
	return out
}

func reservationURL(s string) string {
	u,err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || clean(s) != s {
		return ""
	}
	return s
}

func resultRows(response calil.SearchResponse, isbn string, systems []string, names map[[2]string]string) (searchOutput,error) {
	out := searchOutput{ISBN:isbn,Results:[]searchRow{},FailedSystems:[]string{}}
	found := response.Books[isbn]
	if found == nil {
		target,_ := calil.ISBN13(isbn)
		for k,m := range response.Books {
			converted,err := calil.ISBN13(k)
			if err == nil && converted == target {
				found = m
				break
			}
		}
	}
	if found == nil {
		return out,errors.New("no search results for the specified ISBN")
	}
	for _, id := range systems {
		r,ok := found[id]
		if !ok || (r.Status != "OK" && r.Status != "Cache") || r.LibKey == nil {
			out.FailedSystems = append(out.FailedSystems,id)
			continue
		}
		if len(r.LibKey) == 0 {
			out.Results = append(out.Results,searchRow{Name:id,SystemID:id,Status:"所蔵情報なし"})
			continue
		}
		keys := make([]string,0,len(r.LibKey))
		for k := range r.LibKey {
			keys = append(keys,k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if k == "" || r.LibKey[k] == "" {
				out.FailedSystems = append(out.FailedSystems,id)
				continue
			}
			out.Results = append(out.Results,searchRow{
				Name:clean(first(names[[2]string{id,k}],k)), SystemID:id, Status:clean(r.LibKey[k]),
				URL:calil.LibraryLink(id,k), ReserveURL:reservationURL(r.ReserveURL),
			})
		}
	}
	out.FailedSystems = unique(out.FailedSystems)
	return out,nil
}

func encode(w io.Writer,v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("","  ")
	e.SetEscapeHTML(false)
	return e.Encode(v)
}
