package entities

import "time"

type ICALImportCategory string

const (
	ICALPublicHoliday ICALImportCategory = "public_holiday"
	ICALSchoolHoliday ICALImportCategory = "school_holiday"
)

type ICALEntry struct {
	UID       string    `json:"uid"`
	Title     string    `json:"title"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	IsAllDay  bool      `json:"is_all_day"`
	TimeZone  string    `json:"timezone,omitempty"`
	Location  string    `json:"location,omitempty"`
}

type ICALPreviewRequest struct {
	CalendarID uint               `json:"calendar_id,omitempty"`
	URL        string             `json:"url,omitempty"`
	Content    string             `json:"content,omitempty"`
	FileName   string             `json:"file_name,omitempty"`
	Category   ICALImportCategory `json:"category" binding:"required"`
}

type ICALPreviewResponse struct {
	Category   ICALImportCategory `json:"category"`
	Source     string             `json:"source"`
	Entries    []ICALEntry        `json:"entries"`
	Total      int                `json:"total"`
	Valid      int                `json:"valid"`
	Invalid    int                `json:"invalid"`
	Duplicates int                `json:"duplicates"`
	Errors     []string           `json:"errors"`
	StartTime  *time.Time         `json:"start_time,omitempty"`
	EndTime    *time.Time         `json:"end_time,omitempty"`
}

type ICALCommitRequest struct {
	CalendarID uint               `json:"calendar_id,omitempty"`
	URL        string             `json:"url,omitempty"`
	Source     string             `json:"source,omitempty"`
	Category   ICALImportCategory `json:"category" binding:"required"`
	Entries    []ICALEntry        `json:"entries" binding:"required"`
}

type ICALImportResult struct {
	Created  int                `json:"created"`
	Skipped  int                `json:"skipped"`
	Failed   int                `json:"failed"`
	Category ICALImportCategory `json:"category"`
	Errors   []string           `json:"errors"`
}
