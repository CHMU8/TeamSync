package app

import (
	"regexp"
	"strconv"
	"strings"
)

const maxWorkNumber int64 = 9007199254740991

var workNumberPattern = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)

func parseWorkNumber(value string) (int64, bool) {
	if !workNumberPattern.MatchString(value) {
		return 0, false
	}
	number, err := strconv.ParseInt(value, 10, 64)
	return number, err == nil && number <= maxWorkNumber
}

func (r *Request) nextWorkNumber() int64 {
	counter := r.one("SELECT last_number FROM ts_work_number_counter WHERE id=1 FOR UPDATE")
	if counter == nil || counter.Int("last_number") >= maxWorkNumber {
		abort(503, "WORK_NUMBER_UNAVAILABLE", "工单编号暂时不可用，请联系管理员")
	}
	number := counter.Int("last_number") + 1
	r.exec("UPDATE ts_work_number_counter SET last_number=? WHERE id=1", number)
	return number
}

func (r *Request) workByReference(reference string) Object {
	var row Object
	if number, ok := parseWorkNumber(reference); ok {
		row = r.one("SELECT project_id,id FROM ts_work_item WHERE work_number=?", number)
	} else if ganttID(reference) {
		row = r.one("SELECT project_id,id FROM ts_work_item WHERE id=?", reference)
	}
	if row == nil {
		missing()
	}
	// A short reference does not grant access to its project or restricted scope.
	return r.workRow(row.String("project_id"), row.String("id"), false)
}

func workNumberSearch(value string) (int64, bool) {
	return parseWorkNumber(strings.TrimPrefix(strings.TrimSpace(value), "#"))
}
