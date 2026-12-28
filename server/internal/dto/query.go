package dto

import "net/url"

type Search struct {
	Project, Kind          string
	Params                 url.Values
	From, To, Step, Offset int64
}
type Snapshot struct {
	Ceiling, Latest int64
	Summary         LogSummary
}
type LogBin struct {
	At                      int64
	Count, Errors, Warnings int
}
type LogSummary struct {
	Levels   map[string]int
	Methods  map[string]int
	Timeline []LogBin
	Count    int
}
