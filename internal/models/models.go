package models

import "time"

type UserRole string

const (
	RoleCustomer UserRole = "customer"
	RoleHost     UserRole = "host"
)

type User struct {
	ID           uint     `gorm:"primaryKey"`
	FullName     string   `gorm:"size:120;not null"`
	Email        string   `gorm:"size:180;uniqueIndex;not null"`
	Phone        string   `gorm:"size:40"`
	PasswordHash string   `gorm:"not null"`
	Role         UserRole `gorm:"size:20;not null;default:customer"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Bookings     []Booking          `gorm:"foreignKey:UserID"`
	PushSubs     []PushSubscription `gorm:"foreignKey:UserID"`
}

type Room struct {
	ID             uint                `gorm:"primaryKey"`
	Name           string              `gorm:"size:120;not null"`
	Slug           string              `gorm:"size:120;uniqueIndex;not null"`
	RoomNumber     string              `gorm:"size:30"`
	Description    string              `gorm:"type:text;not null"`
	Capacity       int                 `gorm:"not null"`
	OccupancyRates []RoomOccupancyRate `gorm:"foreignKey:RoomID;constraint:OnDelete:CASCADE;"`
	NightlyRate    float64             `gorm:"type:numeric(10,2);not null"`
	ICalURL        string              `gorm:"size:500"`
	IsActive       bool                `gorm:"not null;default:true"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Images         []RoomImage         `gorm:"foreignKey:RoomID;constraint:OnDelete:CASCADE"`
	Amenities      []RoomAmenity       `gorm:"foreignKey:RoomID;constraint:OnDelete:CASCADE"`
	Bookings       []Booking           `gorm:"foreignKey:RoomID"`
	Blocks         []AvailabilityBlock `gorm:"foreignKey:RoomID"`
}

type RoomOccupancyRate struct {
	RoomID      uint    `gorm:"primaryKey;autoIncrement:false"`
	Guests      int     `gorm:"primaryKey;autoIncrement:false"`
	NightlyRate float64 `gorm:"type:numeric(10,2);not null"`
}

type RoomImage struct {
	ID          uint   `gorm:"primaryKey"`
	RoomID      uint   `gorm:"index;not null"`
	URL         string `gorm:"size:400;not null"`
	Caption     string `gorm:"size:160"`
	SortOrder   int    `gorm:"not null;default:0"`
	ContentType string `gorm:"size:100"`
	Data        []byte `gorm:"type:bytea"`
}

type RoomAmenity struct {
	ID     uint   `gorm:"primaryKey"`
	RoomID uint   `gorm:"index;not null"`
	Label  string `gorm:"size:120;not null"`
}

type Booking struct {
	ID          uint      `gorm:"primaryKey"`
	UserID      uint      `gorm:"index;not null"`
	RoomID      uint      `gorm:"index;not null"`
	TicketToken string    `gorm:"size:64;uniqueIndex;not null"`
	CheckIn     time.Time `gorm:"type:date;index;not null"`
	CheckOut    time.Time `gorm:"type:date;index;not null"`
	Guests      int       `gorm:"not null"`
	Status      string    `gorm:"size:30;not null;default:pending"`
	HostNote    string    `gorm:"type:text"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	User        User            `gorm:"foreignKey:UserID"`
	Room        Room            `gorm:"foreignKey:RoomID"`
	Messages    []TicketMessage `gorm:"foreignKey:BookingID"`
}

type TicketMessage struct {
	ID           uint   `gorm:"primaryKey"`
	BookingID    uint   `gorm:"index;not null"`
	SenderUserID uint   `gorm:"index;not null"`
	SenderRole   string `gorm:"size:20;not null"`
	Body         string `gorm:"type:text;not null"`
	CreatedAt    time.Time
	Booking      Booking `gorm:"foreignKey:BookingID"`
}

type PushSubscription struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"index;not null"`
	Endpoint  string `gorm:"type:text;not null"`
	P256dh    string `gorm:"type:text;not null"`
	Auth      string `gorm:"type:text;not null"`
	CreatedAt time.Time
	User      User `gorm:"foreignKey:UserID"`
}

type AvailabilityBlock struct {
	ID          uint      `gorm:"primaryKey"`
	RoomID      uint      `gorm:"index;not null"`
	StartDate   time.Time `gorm:"type:date;index;not null"`
	EndDate     time.Time `gorm:"type:date;index;not null"`
	Source      string    `gorm:"size:40;not null;default:booking_com"`
	ExternalUID string    `gorm:"size:255;index"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Room        Room `gorm:"foreignKey:RoomID"`
}

type ArrivalState struct {
	ID             uint    `gorm:"primaryKey"`
	BookingID      uint    `gorm:"uniqueIndex;not null"`
	Latitude       float64 `gorm:"type:double precision;not null"`
	Longitude      float64 `gorm:"type:double precision;not null"`
	DistanceMeters float64 `gorm:"type:double precision;not null"`
	SharingActive  bool    `gorm:"not null;default:false"`
	AlertTriggered bool    `gorm:"not null;default:false"`
	UpdatedAt      time.Time
	Booking        Booking `gorm:"foreignKey:BookingID"`
}
