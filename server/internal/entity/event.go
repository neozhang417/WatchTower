package entity

type Event struct {
	ID                               int64
	Project, Service, Kind           string
	At                               int64
	Name, Level, Message             string
	Trace, Span, Parent, User, Agent string
	Function                         string `gorm:"column:func"`
	Resource, Task, Code             string
	Value                            float64
	Failed                           bool
	Extra                            string `gorm:"type:json"`
}

func (Event) TableName() string { return "events" }

type Rule struct {
	Project, Service, Name, Code string `gorm:"primaryKey"`
}

func (Rule) TableName() string { return "rules" }

type IncidentRef struct {
	Project, Fingerprint, Trace string `gorm:"primaryKey"`
	LastSeen                    int64
}

func (IncidentRef) TableName() string { return "incident_refs" }
