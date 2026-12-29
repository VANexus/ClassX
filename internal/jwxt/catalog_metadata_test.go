package jwxt

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyncCourseMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case listPath:
			fmt.Fprint(w, roundLink(strings.Repeat("a", 32)))
		case "/xsxk/xsxk_index":
			fmt.Fprint(w, "<a href='/jsxsd/xsxkjg/comeXkjglb'>选课结果查看及退选</a>")
		case "/xsxkkc/xsxkBxxk":
			fmt.Fprint(w, `{"iTotalRecords":1,"aaData":[
				{"jx0404id":"a","xqid":"2","xf":" 3.0 ","kcmbmc":null}
			]}`)
		case "/xsxkkc/xsxkGgxxkxk":
			fmt.Fprint(w, `{"iTotalRecords":4,"aaData":[
				{"jx0404id":"b","xqid":1,"xf":1.5,"kcmbmc":" 文学与艺术 ","szkcflmc":"通识选修课程"},
				{"jx0404id":"c","xqid":"8","xf":0},
				{"jx0404id":"d","xqid":"9","xf":"--","skdd":"佛山校区"},
				{"jx0404id":"e","xqid":null,"xf":null}
			]}`)
		default:
			fmt.Fprint(w, `{"iTotalRecords":0,"aaData":[]}`)
		}
	}))
	defer server.Close()
	list, err := NewClient(server.URL).SyncCourses(t.Context(), "catalog", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][4]string{
		"a": {"佛山校区", "3", "", ""},
		"b": {"广州校区", "1.5", "文学与艺术", "通识选修课程"},
		"c": {"广东水利电力职业技术学院", "0", "", ""},
		"d": {},
		"e": {},
	}
	if len(list) != len(want) {
		t.Fatalf("got %d classes, want %d", len(list), len(want))
	}
	for _, row := range list {
		got := [4]string{row.Campus, row.Credits, row.Module, row.CourseType}
		if expected, ok := want[row.ClassID]; !ok || got != expected {
			t.Errorf("class %s: got %q, want %q", row.ClassID, got, expected)
		}
		delete(want, row.ClassID)
	}
}
