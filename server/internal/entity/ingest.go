package entity

type Batch struct {
	Token string `gorm:"primaryKey"`
	Ts    int64
}

func (Batch) TableName() string { return "batches" }

type Offset struct {
	File       string `gorm:"primaryKey"`
	Inode      uint64
	Pos, Stamp int64
}

func (Offset) TableName() string { return "offsets" }
