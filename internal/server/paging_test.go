package server

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/qualithm/operator-go"
)

// pagedServer serves two pages of devices: the first with nextCursor "c2",
// the second, asked for with cursor=c2, with a null nextCursor.
func pagedServer(t *testing.T, queries *[]string) *Server {
	t.Helper()
	return newServerWith(func(dryRun bool) (*operator.Client, error) {
		rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			*queries = append(*queries, req.URL.RawQuery)
			body := envelope(`{"items":[{"id":"dev_1"}],"nextCursor":"c2"}`)
			if req.URL.Query().Get("cursor") == "c2" {
				body = envelope(`{"items":[{"id":"dev_2"}],"nextCursor":null}`)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		})
		return operator.New(tok,
			operator.WithDryRun(dryRun),
			operator.WithHTTPClient(&http.Client{Transport: rt}),
			operator.WithTeam("team_1"),
		)
	})
}

// TestListDevicesWalksTwoPages proves an agent can page a list tool to its
// end: it passes each page's nextCursor back as cursor until it is null.
func TestListDevicesWalksTwoPages(t *testing.T) {
	var queries []string
	s := pagedServer(t, &queries)

	var ids []string
	cursor := ""
	for range 3 {
		_, out, err := s.listDevices(ctx(), nil, ListDevicesInput{Cursor: cursor})
		if err != nil || !out.OK {
			t.Fatalf("listDevices: err=%v out=%+v", err, out)
		}
		raw, err := json.Marshal(out.Data)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var page struct {
			Items      []struct{ ID string } `json:"items"`
			NextCursor *string               `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatalf("unmarshal %s: %v", raw, err)
		}
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}

	if strings.Join(ids, ",") != "dev_1,dev_2" {
		t.Errorf("walked %v, want dev_1 then dev_2", ids)
	}
	if len(queries) != 2 || strings.Contains(queries[0], "cursor") || !strings.Contains(queries[1], "cursor=c2") {
		t.Errorf("queries = %q, want no cursor then cursor=c2", queries)
	}
}

// pagedTools lists every registered tool whose input takes a page size.
func pagedTools(t *testing.T) []toolMeta {
	t.Helper()
	var paged []toolMeta
	for _, meta := range registry(t).registered {
		i := fieldByJSONTag(meta.input, "limit")
		if i >= 0 && strings.HasPrefix(meta.input.Field(i).Tag.Get("jsonschema"), "page size") {
			paged = append(paged, meta)
		}
	}
	if len(paged) == 0 {
		t.Fatal("no paged tools registered")
	}
	return paged
}

// TestListToolsRefuseAnOutOfRangeLimit asserts every paged list tool refuses
// a limit the platform would refuse, without sending a request, and sends one
// in range as given.
func TestListToolsRefuseAnOutOfRangeLimit(t *testing.T) {
	for _, meta := range pagedTools(t) {
		t.Run(meta.name, func(t *testing.T) {
			for _, tc := range []struct {
				limit     int
				wantQuery string
			}{
				{limit: -1},
				{limit: 101},
				{limit: 1, wantQuery: "limit=1"},
				{limit: 100, wantQuery: "limit=100"},
			} {
				rec := &record{}
				s := testServer(t, 200, envelope(`{"items":[],"nextCursor":null}`), rec)
				s.MCPServer("test")
				bound := findMeta(t, s, meta.name)
				in := reflect.ValueOf(zeroInput(t, bound, false))
				v := reflect.New(in.Type()).Elem()
				v.Set(in)
				v.Field(fieldByJSONTag(bound.input, "limit")).SetInt(int64(tc.limit))
				_, out, err := bound.invoke(ctx(), v.Interface())
				if err != nil {
					t.Fatalf("limit %d: invoke: %v", tc.limit, err)
				}
				if tc.wantQuery == "" {
					if out.OK || out.Code != codeError || !strings.Contains(out.Message, "pass 1 to 100") {
						t.Errorf("limit %d: result = %+v; want a refusal naming the range", tc.limit, out)
					}
					if rec.method != "" {
						t.Errorf("limit %d: sent %s %s; want no request", tc.limit, rec.method, rec.path)
					}
					continue
				}
				if !out.OK {
					t.Errorf("limit %d: result = %+v; want success", tc.limit, out)
				}
				if !strings.Contains("&"+rec.query+"&", "&"+tc.wantQuery+"&") {
					t.Errorf("limit %d: query = %q; want %s", tc.limit, rec.query, tc.wantQuery)
				}
			}
		})
	}
}
