package usage

import "time"

var london = func() *time.Location {
	l, err := time.LoadLocation("Europe/London")
	if err != nil {
		panic(err) // the data is built in
	}
	return l
}()

// UKDay is the day it is in the UK, as midnight UTC.
func UKDay(t time.Time) time.Time {
	y, m, d := t.In(london).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Start is the first day of the period holding day. A week starts on Monday.
func Start(period string, day time.Time) time.Time {
	switch period {
	case Week:
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	case Month:
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	return day
}

// Step is the start of the period n after the one starting at start.
func Step(period string, start time.Time, n int) time.Time {
	switch period {
	case Week:
		return start.AddDate(0, 0, 7*n)
	case Month:
		return start.AddDate(0, n, 0)
	}
	return start.AddDate(0, 0, n)
}
