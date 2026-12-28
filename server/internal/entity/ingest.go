package entity

type Batch struct {
	Token string `gorm:"primaryKey;size:128"`
	Ts    int64  `gorm:"index:ts"`
}

func (Batch) TableName() string { return "batches" }

type Offset struct {
	File  string `gorm:"primaryKey;size:512"`
	Inode uint64
	Pos   int64
	Stamp int64
}

func (Offset) TableName() string { return "offsets" }
