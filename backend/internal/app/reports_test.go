package app

import (
	"strings"
	"testing"
	"time"
)

func TestReportWeekUsesShanghaiAndExclusiveEnd(t *testing.T) {
	observed := time.Date(2026, 10, 4, 16, 30, 0, 0, time.UTC)
	start, end := reportWeek("", observed)
	if start.Format(time.DateOnly) != "2026-10-05" || end.Format(time.DateOnly) != "2026-10-12" || start.UTC().Hour() != 16 {
		t.Fatal("week shifted to UTC", start, end)
	}
	if !inReportPeriod("2026-10-04T16:00:00Z", start, end) || inReportPeriod("2026-10-11T16:00:00Z", start, end) || inReportPeriod("invalid", start, end) {
		t.Fatal("report boundary wrong")
	}
	for _, value := range []string{"2026-10-06", "bad", "2026-10-12"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("invalid or future week accepted: %s", value)
				}
			}()
			reportWeek(value, observed)
		}()
	}
}

func TestReportMarkdownKeepsFactsAndTreatsTitleAsText(t *testing.T) {
	item := Object{"itemKey": "REAL-7", "title": "标题](https://other.example)\n<script>", "status": "TODO", "sourceUrl": "https://teamsync.example/projects/p/work-items/w", "events": Rows{Object{"createdAt": "2026-10-05T01:00:00Z", "actorName": "真实成员", "action": "COMMENTED", "note": "本周实际反馈"}}, "eventTotal": 6}
	report := Object{"scope": "mine", "period": Object{"startDate": "2026-10-05", "endDate": "2026-10-11"}, "observedAt": time.Date(2026, 10, 5, 2, 0, 0, 0, time.UTC), "completed": Rows{}, "created": Rows{}, "progress": Rows{item}, "pendingNow": Rows{}, "documents": Rows{}, "truncated": true}
	markdown := weeklyMarkdown(report)
	for _, value := range []string{"REAL-7", "/work-items/w", "本周实际反馈", "新增反馈", "待确认", "最近 5 条记录", "不覆盖全部记录", "当前待跟进"} {
		if !strings.Contains(markdown, value) {
			t.Errorf("missing report fact: %s", value)
		}
	}
	if strings.Contains(markdown, "标题](") || strings.Contains(markdown, "<script>") {
		t.Fatal("untrusted title changed Markdown structure")
	}
}
