package entity

type Event struct {
	ID       int64  `gorm:"index:bytime,priority:4,sort:desc;index:byservice,priority:5,sort:desc;index:bylevel,priority:5,sort:desc"`
	Project  string `gorm:"size:48;index:bytime,priority:1;index:bytrace,priority:1;index:byservice,priority:1;index:bylevel,priority:1"`
	Service  string `gorm:"size:48;index:byservice,priority:3"`
	Kind     string `gorm:"size:24;index:bytime,priority:2;index:byservice,priority:2;index:bylevel,priority:2"`
	At       int64  `gorm:"index:bytime,priority:3,sort:desc;index:byservice,priority:4,sort:desc;index:bylevel,priority:4,sort:desc;index:expiry,priority:1"`
	Name     string `gorm:"type:text"`
	Level    string `gorm:"size:24;index:bylevel,priority:3"`
	Message  string `gorm:"type:mediumtext"`
	Trace    string `gorm:"size:255;index:bytrace,priority:2"`
	Span     string `gorm:"size:255"`
	Parent   string `gorm:"size:255"`
	User     string `gorm:"type:text"`
	Agent    string `gorm:"type:text"`
	Function string `gorm:"column:func;type:text"`
	Resource string `gorm:"type:text"`
	Task     string `gorm:"type:text"`
	Code     string `gorm:"type:text"`
	Value    float64
	Failed   bool
	Extra    string `gorm:"type:json"`
}

func (Event) TableName() string { return "events" }

type Rule struct {
	Project string `gorm:"primaryKey;size:48"`
	Service string `gorm:"primaryKey;size:48"`
	Name    string `gorm:"primaryKey;size:384"`
	Code    string `gorm:"primaryKey;size:128"`
}

func (Rule) TableName() string { return "rules" }

type IncidentRef struct {
	Project     string `gorm:"primaryKey;size:48;index:lookup_trace,priority:1"`
	Fingerprint string `gorm:"primaryKey;type:char(64) CHARACTER SET ascii"`
	Trace       string `gorm:"primaryKey;size:255;index:lookup_trace,priority:2"`
	LastSeen    int64  `gorm:"index:last_seen"`
}

func (IncidentRef) TableName() string { return "incident_refs" }
