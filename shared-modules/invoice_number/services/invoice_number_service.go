package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AgileExecutives/ae-framework/shared-modules/invoice_number/entities"
	repo "github.com/AgileExecutives/ae-framework/shared-modules/invoice_number/repo"

	// optional serverbase settings service
	sbsettings "github.com/AgileExecutives/ae-framework/serverbase/pkg/settings/services"
	"gorm.io/gorm"
)

// InvoiceNumberConfig defines invoice number format configuration
type InvoiceNumberConfig struct {
	Prefix       string
	YearFormat   string
	MonthFormat  string
	Padding      int
	Separator    string
	ResetMonthly bool
	DocumentType string
}

const (
	DocumentTypeInvoice    = "invoice"
	DocumentTypeCreditNote = "credit_note"
	DocumentTypeReminder   = "reminder"
)

// DefaultInvoiceConfig returns the default configuration
func DefaultInvoiceConfig() InvoiceNumberConfig {
	return InvoiceNumberConfig{
		Prefix:       "INV",
		YearFormat:   "YYYY",
		MonthFormat:  "MM",
		Padding:      4,
		Separator:    "-",
		ResetMonthly: true,
		DocumentType: DocumentTypeInvoice,
	}
}

// InvoiceNumberService handles invoice number generation with database
type InvoiceNumberService struct {
	db *gorm.DB
	// optional pointer to serverbase settings service
	settingsSvc *sbsettings.SettingsService
	mutex       sync.Mutex
	cacheTTL    time.Duration
	lockTimeout time.Duration
	repo        repo.InvoiceNumberRepo
}

// NewInvoiceNumberService creates a new invoice number service
func NewInvoiceNumberService(db *gorm.DB) *InvoiceNumberService {
	return &InvoiceNumberService{
		db:          db,
		settingsSvc: nil,
		cacheTTL:    24 * time.Hour,
		lockTimeout: 5 * time.Second,
	}
}

// NewInvoiceNumberServiceWithSettings creates a new service and wires a SettingsService.
func NewInvoiceNumberServiceWithSettings(db *gorm.DB, ss *sbsettings.SettingsService) *InvoiceNumberService {
	s := NewInvoiceNumberService(db)
	if ss != nil {
		s.SetSettingsService(ss)
	}
	return s
}

// NewInvoiceNumberServiceWithRepo creates service backed by an explicit repo (in-memory or gorm adapter)
func NewInvoiceNumberServiceWithRepo(r repo.InvoiceNumberRepo) *InvoiceNumberService {
	return &InvoiceNumberService{repo: r, cacheTTL: 24 * time.Hour, lockTimeout: 5 * time.Second}
}

// SetSettingsService wires an optional SettingsService used to obtain per-tenant
// invoice formatting settings. This is optional; when not set defaults are used.
func (s *InvoiceNumberService) SetSettingsService(ss *sbsettings.SettingsService) {
	s.settingsSvc = ss
}

// GenerateInvoiceNumber generates the next invoice number
func (s *InvoiceNumberService) GenerateInvoiceNumber(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	config InvoiceNumberConfig,
) (*entities.InvoiceNumberResponse, error) {
	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	// Use mutex for concurrency control
	s.mutex.Lock()
	defer s.mutex.Unlock()

	for attempt := 0; attempt < 100; attempt++ {
		sequence, err := s.getNextSequenceFromDB(ctx, tenantID, organizationID, year, month, config)
		if err != nil {
			return nil, fmt.Errorf("failed to get next sequence: %w", err)
		}

		invoiceNumber := s.formatInvoiceNumber(year, month, sequence, config)
		log := &entities.InvoiceNumberLog{
			TenantID:       tenantID,
			OrganizationID: organizationID,
			InvoiceNumber:  invoiceNumber,
			Year:           year,
			Month:          month,
			Sequence:       sequence,
			Status:         "active",
			ReferenceType:  config.DocumentType,
			GeneratedAt:    now,
		}

		var saveErr error
		if s.repo != nil {
			saveErr = s.repo.CreateLog(ctx, log)
		} else if s.db != nil {
			saveErr = s.db.Create(log).Error
		} else {
			return nil, fmt.Errorf("invoice number service has no repository or database")
		}
		if saveErr == nil {
			response := log.ToResponse()
			response.Format = s.getFormatString(config)
			return &response, nil
		}
		if isInvoiceNumberUniqueViolation(saveErr) {
			continue
		}
		return nil, fmt.Errorf("failed to save log: %w", saveErr)
	}

	return nil, fmt.Errorf("could not generate a unique invoice number after 100 attempts")
}

func isInvoiceNumberUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "idx_tenant_invoice_number") ||
		strings.Contains(message, "duplicate key") ||
		strings.Contains(message, "unique constraint") ||
		strings.Contains(message, "unique violation")
}

// GenerateNextInvoiceNumber generates the next invoice number using settings
func (s *InvoiceNumberService) GenerateNextInvoiceNumber(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
) (*entities.InvoiceNumberResponse, error) {
	// Try to fetch configuration from SettingsService if wired
	config := DefaultInvoiceConfig()
	if s.settingsSvc != nil {
		// SettingsService expects organizationID as string
		orgStr := strconv.FormatUint(uint64(organizationID), 10)
		if domainSettings, err := s.settingsSvc.GetDomainSettings(tenantID, orgStr, "invoice"); err == nil {
			// Map domainSettings into InvoiceNumberConfig where possible
			if v, ok := domainSettings["invoice_prefix"].(string); ok {
				config.Prefix = v
			}
			if v, ok := domainSettings["year_format"].(string); ok {
				config.YearFormat = v
			}
			if v, ok := domainSettings["month_format"].(string); ok {
				config.MonthFormat = v
			}
			if v, ok := domainSettings["padding"].(float64); ok {
				config.Padding = int(v)
			}
			if v, ok := domainSettings["separator"].(string); ok {
				config.Separator = v
			}
			if v, ok := domainSettings["reset_monthly"].(bool); ok {
				config.ResetMonthly = v
			}
		}
	}

	return s.GenerateInvoiceNumber(ctx, tenantID, organizationID, config)
}

// GenerateCreditNoteNumber generates a number from the separate credit-note
// document sequence. The caller may provide tenant/organization-specific format
// settings through config.
func (s *InvoiceNumberService) GenerateCreditNoteNumber(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	config InvoiceNumberConfig,
) (*entities.InvoiceNumberResponse, error) {
	config.DocumentType = DocumentTypeCreditNote
	return s.GenerateInvoiceNumber(ctx, tenantID, organizationID, config)
}

// GenerateReminderNumber generates a number for reminder documents.
func (s *InvoiceNumberService) GenerateReminderNumber(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	config InvoiceNumberConfig,
) (*entities.InvoiceNumberResponse, error) {
	config.DocumentType = DocumentTypeReminder
	return s.GenerateInvoiceNumber(ctx, tenantID, organizationID, config)
}

// Original settings integration (commented out for now):
/*
func (s *InvoiceNumberService) GenerateNextInvoiceNumberWithSettings(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
) (*entities.InvoiceNumberResponse, error) {
	// Get invoice accessor
	invoiceAccessor, err := s.settingsManager.GetModuleAccessor("invoice")
	if err != nil {
		return nil, fmt.Errorf("failed to get invoice settings accessor: %w", err)
	}

	// Get settings from the accessor
	prefix, err := invoiceAccessor.GetString("invoice_prefix")
	if err != nil {
		prefix = "INV" // Fallback default
	}

	// Get next invoice number and auto-increment
	nextNumber, err := invoiceAccessor.GetInt("next_invoice_number")
	if err != nil {
		nextNumber = 1000 // Fallback default
	}

	// Increment the next invoice number
	if err := invoiceAccessor.SetInt("next_invoice_number", nextNumber+1); err != nil {
		return nil, fmt.Errorf("failed to increment invoice number: %w", err)
	}

	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	// Create a simplified config using settings
	config := InvoiceNumberConfig{
		Prefix:       prefix,
		YearFormat:   "YYYY",
		MonthFormat:  "MM",
		Padding:      4,
		Separator:    "-",
		ResetMonthly: false, // Use continuous numbering by default
	}

	// Format the invoice number as: PREFIX-YYYY-NUMBER (e.g., INV-2025-1000)
	invoiceNumber := fmt.Sprintf("%s-%04d-%0*d", prefix, year, config.Padding, nextNumber)

	// Save to log
	log := &entities.InvoiceNumberLog{
		TenantID:       tenantID,
		OrganizationID: organizationID,
		InvoiceNumber:  invoiceNumber,
		Year:           year,
		Month:          month,
		Sequence:       nextNumber,
		Status:         "active",
		GeneratedAt:    now,
	}

	if err := s.db.Create(log).Error; err != nil {
		return nil, fmt.Errorf("failed to save invoice number log: %w", err)
	}

	response := log.ToResponse()
	response.Format = fmt.Sprintf("%s-YYYY-NNNN", prefix)
	return &response, nil
}
*/

// getNextSequenceFromDB gets sequence from database
func (s *InvoiceNumberService) getNextSequenceFromDB(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	year int,
	month int,
	config InvoiceNumberConfig,
) (int, error) {
	if s.repo != nil {
		format := s.getFormatString(config)
		rec, err := s.repo.Find(ctx, tenantID, organizationID, year, month, format)
		if err != nil {
			// treat as not found
			rec = nil
		}
		if rec == nil {
			r := &entities.InvoiceNumber{
				TenantID:       tenantID,
				OrganizationID: organizationID,
				Year:           year,
				Month:          month,
				Sequence:       1,
				Format:         s.getFormatString(config),
				LastNumber:     s.formatInvoiceNumber(year, month, 1, config),
			}
			if err := s.repo.Create(ctx, r); err != nil {
				return 0, err
			}
			return 1, nil
		}
		rec.Sequence++
		rec.LastNumber = s.formatInvoiceNumber(year, month, rec.Sequence, config)
		if err := s.repo.Update(ctx, rec); err != nil {
			return 0, err
		}
		return rec.Sequence, nil
	}

	var record entities.InvoiceNumber

	err := s.db.Where(
		"tenant_id = ? AND organization_id = ? AND year = ? AND month = ? AND format = ?",
		tenantID, organizationID, year, month, s.getFormatString(config),
	).First(&record).Error

	if err == gorm.ErrRecordNotFound {
		record = entities.InvoiceNumber{
			TenantID:       tenantID,
			OrganizationID: organizationID,
			Year:           year,
			Month:          month,
			Sequence:       1,
			Format:         s.getFormatString(config),
			LastNumber:     s.formatInvoiceNumber(year, month, 1, config),
		}
		if err := s.db.Create(&record).Error; err != nil {
			return 0, err
		}
		return 1, nil
	} else if err != nil {
		return 0, err
	}

	record.Sequence++
	record.LastNumber = s.formatInvoiceNumber(year, month, record.Sequence, config)
	if err := s.db.Save(&record).Error; err != nil {
		return 0, err
	}

	return record.Sequence, nil
}

// formatInvoiceNumber formats the invoice number
func (s *InvoiceNumberService) formatInvoiceNumber(
	year int,
	month int,
	sequence int,
	config InvoiceNumberConfig,
) string {
	parts := []string{}
	if config.Prefix != "" {
		parts = append(parts, config.Prefix)
	}
	if config.YearFormat == "YYYY" {
		parts = append(parts, fmt.Sprintf("%04d", year))
	} else if config.YearFormat == "YY" {
		parts = append(parts, fmt.Sprintf("%02d", year%100))
	}
	if config.MonthFormat == "MM" {
		parts = append(parts, fmt.Sprintf("%02d", month))
	} else if config.MonthFormat == "M" {
		parts = append(parts, strconv.Itoa(month))
	}
	parts = append(parts, fmt.Sprintf("%0*d", config.Padding, sequence))
	return strings.Join(parts, config.Separator)
}

// getFormatString returns format string
func (s *InvoiceNumberService) getFormatString(config InvoiceNumberConfig) string {
	parts := []string{}
	if config.Prefix != "" {
		parts = append(parts, config.Prefix)
	}
	if config.YearFormat != "" {
		parts = append(parts, "{"+config.YearFormat+"}")
	}
	if config.MonthFormat != "" {
		parts = append(parts, "{"+config.MonthFormat+"}")
	}
	parts = append(parts, fmt.Sprintf("{SEQ:%d}", config.Padding))
	return strings.Join(parts, config.Separator)
}

// GetCurrentSequence gets current sequence without incrementing
func (s *InvoiceNumberService) GetCurrentSequence(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	year int,
	month int,
) (int, error) {
	var record entities.InvoiceNumber
	err := s.db.Where(
		"tenant_id = ? AND organization_id = ? AND year = ? AND month = ?",
		tenantID, organizationID, year, month,
	).First(&record).Error

	if err == gorm.ErrRecordNotFound {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return record.Sequence, nil
}

// VoidInvoiceNumber marks invoice number as voided
func (s *InvoiceNumberService) VoidInvoiceNumber(
	ctx context.Context,
	tenantID uint,
	invoiceNumber string,
) error {
	return s.db.Model(&entities.InvoiceNumberLog{}).
		Where("tenant_id = ? AND invoice_number = ?", tenantID, invoiceNumber).
		Update("status", "voided").Error
}

// GetInvoiceNumberHistory retrieves history
func (s *InvoiceNumberService) GetInvoiceNumberHistory(
	ctx context.Context,
	tenantID uint,
	organizationID uint,
	year int,
	month int,
	page int,
	pageSize int,
) ([]entities.InvoiceNumberLog, int64, error) {
	var logs []entities.InvoiceNumberLog
	var total int64

	query := s.db.Model(&entities.InvoiceNumberLog{}).Where("tenant_id = ?", tenantID)

	if organizationID > 0 {
		query = query.Where("organization_id = ?", organizationID)
	}
	if year > 0 {
		query = query.Where("year = ?", year)
	}
	if month > 0 {
		query = query.Where("month = ?", month)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Order("generated_at DESC").Offset(offset).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}
