package calil

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

type counter struct { calls []int }
func (c *counter) Consume(_ context.Context, _ string, n int) error {
	c.calls = append(c.calls,n)
	return nil
}

func TestLibraries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/library" || q.Get("pref") != "長崎県" || q.Get("city") != "諫早市" || !q.Has("callback") || q.Get("callback") != "" || q.Get("appkey") != "test-key" {
			t.Errorf("unexpected query: %v",q)
		}
		fmt.Fprint(w,`[{"systemid":"Test_City","libkey":"本館","formal":"テスト図書館"}]`)
	}))
	defer server.Close()
	limiter := &counter{}
	c := New("test-key",limiter)
	c.baseURL = server.URL
	result,err := c.Libraries(context.Background(),LibraryQuery{Pref:"長崎県",City:"諫早市"})
	if err != nil || len(result) != 1 || result[0].LibKey != "本館" || !reflect.DeepEqual(limiter.calls,[]int{1}) {
		t.Fatalf("result=%v err=%v counts=%v",result,err,limiter.calls)
	}
}

func TestSearchPolling(t *testing.T) {
	requests := make(chan string,2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/check" || q.Get("appkey") != "test-key" || q.Get("callback") != "no" {
			t.Error("bad request")
		}
		if q.Get("session") == "" {
			requests <- q.Get("systemid")
			fmt.Fprint(w,`{"continue":1,"session":"test-session"}`)
		} else {
			requests <- q.Get("session")
			fmt.Fprint(w,`{"continue":0,"books":{"9784101010014":{"Test_City":{"status":"OK","libkey":{"本館":"貸出可"}}}}}`)
		}
	}))
	defer server.Close()
	limiter := &counter{}
	c := New("test-key",limiter)
	c.baseURL = server.URL
	c.interval = time.Millisecond
	out,err := c.Search(context.Background(),"9784101010014",[]string{"Test_City"})
	if err != nil || out.Books["9784101010014"]["Test_City"].LibKey["本館"] != "貸出可" {
		t.Fatalf("result=%v err=%v",out,err)
	}
	if !reflect.DeepEqual(limiter.calls,[]int{1}) {
		t.Fatalf("counts=%v",limiter.calls)
	}
	if len(requests) != 2 || <-requests != "Test_City" || <-requests != "test-session" {
		t.Fatal("unexpected request parameters")
	}
}

func TestCancelPolling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		fmt.Fprint(w,`{"continue":1,"session":"test"}`)
	}))
	defer server.Close()
	c := New("test-key",nil)
	c.baseURL = server.URL
	ctx,cancel := context.WithTimeout(context.Background(),30*time.Millisecond)
	defer cancel()
	_,err := c.Search(ctx,"9784101010014",[]string{"Test_City"})
	if err == nil {
		t.Fatal("expected timeout")
	}
}

func TestHTTPErrorDoesNotDiscloseKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w,"secret-api-key")
	}))
	defer server.Close()
	c := New("secret-api-key",nil)
	c.baseURL = server.URL
	_,err := c.Libraries(context.Background(),LibraryQuery{Pref:"長崎県"})
	if err == nil || strings.Contains(err.Error(),"secret-api-key") {
		t.Fatalf("err=%v",err)
	}
}
