package workflow

import "fmt"

// VATCategory identifies a German VAT category.
type VATCategory string

const (
	VATCategoryExemptHealthcare VATCategory = "exempt_heilberuf" // §4 Nr.14 UStG
	VATCategoryStandard         VATCategory = "taxable_standard" // 19%
	VATCategoryReduced          VATCategory = "taxable_reduced"  // 7%
	VATCategoryCustom           VATCategory = "custom"           // Custom rate
)

// DefaultVATExemptionTextDE is the default German exemption text for
// healthcare services (§4 Nr. 14 UStG).
const DefaultVATExemptionTextDE = "Umsatzsteuerfrei gemäß §4 Nr. 14 UStG"

// VATCategoryInfo contains details about a VAT category.
type VATCategoryInfo struct {
	Category      VATCategory
	Rate          float64
	IsExempt      bool
	ExemptionText string
	Description   string
}

// VATCategories returns all predefined VAT categories.
func VATCategories() []VATCategoryInfo {
	return []VATCategoryInfo{
		{
			Category:      VATCategoryExemptHealthcare,
			Rate:          0.0,
			IsExempt:      true,
			ExemptionText: DefaultVATExemptionTextDE,
			Description:   "Healthcare services exempt from VAT (§4 Nr.14 UStG)",
		},
		{
			Category:      VATCategoryStandard,
			Rate:          19.0,
			IsExempt:      false,
			ExemptionText: "",
			Description:   "Standard VAT rate (19%)",
		},
		{
			Category:      VATCategoryReduced,
			Rate:          7.0,
			IsExempt:      false,
			ExemptionText: "",
			Description:   "Reduced VAT rate (7%)",
		},
	}
}

// VATCategoryByName returns VAT category info by category name.
func VATCategoryByName(category VATCategory) (*VATCategoryInfo, error) {
	for _, cat := range VATCategories() {
		if cat.Category == category {
			info := cat
			return &info, nil
		}
	}
	return nil, fmt.Errorf("VAT category not found: %s", category)
}

// VATCategoryForRate returns the VAT category for a given rate.
func VATCategoryForRate(rate float64, isExempt bool) VATCategory {
	if isExempt {
		return VATCategoryExemptHealthcare
	}
	if rate == 19.0 {
		return VATCategoryStandard
	}
	if rate == 7.0 {
		return VATCategoryReduced
	}
	return VATCategoryCustom
}

// VATLine is the entity-agnostic representation of a single invoice line for
// VAT calculation and validation.
type VATLine struct {
	Description   string
	NetAmount     float64
	Rate          float64
	Exempt        bool
	ExemptionText string
}

// VATBreakdownItem represents a single VAT rate breakdown.
type VATBreakdownItem struct {
	Rate          float64 `json:"rate"`
	IsExempt      bool    `json:"is_exempt"`
	ExemptionText string  `json:"exemption_text,omitempty"`
	NetAmount     float64 `json:"net_amount"`
	TaxAmount     float64 `json:"tax_amount"`
	GrossAmount   float64 `json:"gross_amount"`
}

// VATSummary represents the VAT breakdown for an invoice.
type VATSummary struct {
	SubtotalAmount float64            `json:"subtotal_amount"`
	TaxAmount      float64            `json:"tax_amount"`
	TotalAmount    float64            `json:"total_amount"`
	VATBreakdown   []VATBreakdownItem `json:"vat_breakdown"`
}

// CalculateVAT calculates VAT totals for the given lines and provides a
// breakdown grouped by rate (taxable lines) and exemption text (exempt lines).
func CalculateVAT(lines []VATLine) VATSummary {
	rateMap := make(map[float64]*VATBreakdownItem)
	exemptMap := make(map[string]*VATBreakdownItem)

	var totalSubtotal float64
	var totalTax float64

	for _, line := range lines {
		if line.Exempt {
			key := line.ExemptionText
			if key == "" {
				key = DefaultVATExemptionTextDE
			}
			if _, exists := exemptMap[key]; !exists {
				exemptMap[key] = &VATBreakdownItem{
					Rate:          0.0,
					IsExempt:      true,
					ExemptionText: key,
				}
			}
			exemptMap[key].NetAmount += line.NetAmount
			exemptMap[key].GrossAmount += line.NetAmount
			totalSubtotal += line.NetAmount
		} else {
			rate := line.Rate
			if _, exists := rateMap[rate]; !exists {
				rateMap[rate] = &VATBreakdownItem{Rate: rate}
			}
			taxAmount := line.NetAmount * (rate / 100.0)
			rateMap[rate].NetAmount += line.NetAmount
			rateMap[rate].TaxAmount += taxAmount
			rateMap[rate].GrossAmount += line.NetAmount + taxAmount
			totalSubtotal += line.NetAmount
			totalTax += taxAmount
		}
	}

	var breakdown []VATBreakdownItem
	for _, item := range exemptMap {
		breakdown = append(breakdown, *item)
	}
	for _, item := range rateMap {
		breakdown = append(breakdown, *item)
	}

	return VATSummary{
		SubtotalAmount: totalSubtotal,
		TaxAmount:      totalTax,
		TotalAmount:    totalSubtotal + totalTax,
		VATBreakdown:   breakdown,
	}
}

// ValidateVATLines validates that all lines have a consistent VAT configuration.
func ValidateVATLines(lines []VATLine) error {
	for i, line := range lines {
		if line.Exempt && line.ExemptionText == "" {
			return fmt.Errorf("item %d ('%s') is VAT exempt but missing exemption text", i+1, line.Description)
		}
		if !line.Exempt && line.Rate == 0 {
			return fmt.Errorf("item %d ('%s') is taxable but has 0%% VAT rate", i+1, line.Description)
		}
		if line.Rate < 0 || line.Rate > 100 {
			return fmt.Errorf("item %d ('%s') has invalid VAT rate: %.2f%%", i+1, line.Description, line.Rate)
		}
	}
	return nil
}

// LineTax calculates the tax amount for a single line.
func LineTax(netAmount, rate float64, exempt bool) float64 {
	if exempt {
		return 0.0
	}
	return netAmount * (rate / 100.0)
}

// LineGross calculates the gross amount for a single line.
func LineGross(netAmount, rate float64, exempt bool) float64 {
	return netAmount + LineTax(netAmount, rate, exempt)
}
