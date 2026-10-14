package app

import (
	"reflect"
	"strings"
	"testing"
)

func TestManualCodeInputNormalizationAndLinks(t *testing.T) {
	link := "https://git.example.com/team/repo/-/commit/" + strings.Repeat("A", 40) + "#diff"
	got := manualCodeInputs(Object{"manualCodeReferences": []string{" ABC1234 ", "abc1234", link, "修复结果见当前分支", " "}}, 0)
	if !reflect.DeepEqual(got, []string{"abc1234", link, "修复结果见当前分支"}) {
		t.Fatal(got)
	}
	if manualCodeSHA(link) != strings.Repeat("a", 40) || manualCodeSHA("abcdef7") != "abcdef7" || manualCodeSHA("代码说明") != "" {
		t.Fatal("manual SHA extraction")
	}
	if manualCodeURL("javascript:alert(1)") != "" || manualCodeURL("data:text/html,test") != "" || manualCodeURL("file:///tmp/code") != "" {
		t.Fatal("non-HTTP reference became clickable")
	}
	if manualCodeHash([]string{"one", "two"}) != manualCodeHash([]string{"two", "one"}) {
		t.Fatal("reference order changed retry identity")
	}
}

func TestManualCodeInputBounds(t *testing.T) {
	for _, test := range []struct {
		body     Object
		verified int
	}{
		{Object{"manualCodeReferences": []string{strings.Repeat("x", 2049)}}, 0},
		{Object{"manualCodeReferences": []string{"line\nsecond"}}, 0},
		{Object{"manualCodeReferences": []string{"https://name:fixture@git.example.com/repo"}}, 0},
		{Object{"manualCodeReferences": []string{"abcdef7"}}, 10},
		{Object{"manualCodeReferences": []any{17}}, 0},
	} {
		func() {
			defer func() {
				if _, ok := recover().(Error); !ok {
					t.Error("invalid manual reference was accepted")
				}
			}()
			manualCodeInputs(test.body, test.verified)
		}()
	}
}
