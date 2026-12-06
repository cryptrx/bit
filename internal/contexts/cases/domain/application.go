// Package domain — cases bağlamının çekirdek kuralları.
//
// SAF Go: yalnız stdlib + paylaşılan çekirdek tipler. Django/framework YOK.
// Tüm iş kuralları buradadır; HTTP ve DB bu paketi import eder, tersi olmaz.
package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrInvalidCategory    = errors.New("geçersiz başvuru kategorisi")
	ErrInvalidTransition  = errors.New("geçersiz durum geçişi")
	ErrAlreadyTriaged     = errors.New("başvuru zaten triyaj edilmiş")
	ErrNotTriaged         = errors.New("başvuru triyaj edilmemiş")
	ErrAlreadyAssigned    = errors.New("vaka zaten atanmış")
	ErrExpertInactive     = errors.New("uzman aktif değil")
	ErrExpertAtCapacity   = errors.New("uzman kapasitesi dolu")
	ErrAppointmentPast    = errors.New("randevu geçmişte olamaz")
	ErrAppointmentTooLong = errors.New("randevu süresi 30-180 dakika olmalı")
	ErrAppointmentClash   = errors.New("uzmanın bu saatte başka randevusu var")
	ErrEmptyDescription   = errors.New("açıklama boş olamaz")
	ErrDescriptionTooLong = errors.New("açıklama 5000 karakteri aşamaz")
)

// Category — başvuru kategorisi.
type Category string

// Kategori değerleri (başvuru türü).
const (
	CategoryMobbing        Category = "mobbing"
	CategoryHarassment     Category = "harassment"
	CategoryDiscrimination Category = "discrimination"
	CategoryRetaliation    Category = "retaliation"
	CategoryOther          Category = "other"
)

// ParseCategory — metinden kategori üretir.
func ParseCategory(raw string) (Category, error) {
	c := Category(strings.ToLower(strings.TrimSpace(raw)))
	switch c {
	case CategoryMobbing, CategoryHarassment, CategoryDiscrimination, CategoryRetaliation, CategoryOther:
		return c, nil
	default:
		return "", ErrInvalidCategory
	}
}

// Priority — triage sonucu öncelik bandı.
type Priority string

// Öncelik bantları (triage çıktısı).
const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

// SLAHours — önceliğe göre ilk yanıt süresi (saat).
func (p Priority) SLAHours() int {
	switch p {
	case PriorityCritical:
		return 4
	case PriorityHigh:
		return 24
	case PriorityMedium:
		return 72
	case PriorityLow:
		return 120
	default:
		return 120
	}
}

// TriageInput — triage puanlamasının girdisi (saf veri).
type TriageInput struct {
	Ongoing      bool // taciz hâlâ devam ediyor
	PhysicalRisk bool // fiziksel tehdit / sağlık riski
	HealthImpact bool // ruhsal/fiziksel sağlık etkilenmiş
	HasEvidence  bool // yazılı/sesli delil var
	IsManagement bool // yönetim kademesinden geliyor (güç dengesizliği)
}

// Triage — puan ve öncelik üretir (saf fonksiyon).
//
// Puanlama (denetim raporundaki triage ihtiyacı):
//
//	devam eden taciz      +3
//	fiziksel risk         +5
//	sağlık etkisi         +3
//	delil var             +1
//	yönetim kaynaklı      +2
//
// Bantlar: 0-2 düşük · 3-5 orta · 6-8 yüksek · 9+ kritik
func Triage(in TriageInput) (score int, p Priority) {
	if in.Ongoing {
		score += 3
	}
	if in.PhysicalRisk {
		score += 5
	}
	if in.HealthImpact {
		score += 3
	}
	if in.HasEvidence {
		score++
	}
	if in.IsManagement {
		score += 2
	}

	switch {
	case score >= 9:
		return score, PriorityCritical
	case score >= 6:
		return score, PriorityHigh
	case score >= 3:
		return score, PriorityMedium
	default:
		return score, PriorityLow
	}
}

// ApplicationStatus — başvuru yaşam döngüsü.
type ApplicationStatus string

// Başvuru durumları (yaşam döngüsü).
const (
	AppNew       ApplicationStatus = "new"
	AppTriaged   ApplicationStatus = "triaged"
	AppAssigned  ApplicationStatus = "assigned"
	AppConverted ApplicationStatus = "converted"
	AppRejected  ApplicationStatus = "rejected"
)

// canTransition — izinli geçişler (tek doğruluk kaynağı).
var canTransition = map[ApplicationStatus]map[ApplicationStatus]bool{
	AppNew:      {AppTriaged: true, AppRejected: true},
	AppTriaged:  {AppAssigned: true, AppConverted: true, AppRejected: true},
	AppAssigned: {AppConverted: true, AppRejected: true},
}

func (s ApplicationStatus) canGoTo(next ApplicationStatus) bool {
	return canTransition[s][next]
}

// Application — başvuru aggregate kökü.
type Application struct {
	ID          string
	ApplicantID string // kimlik bağlamındaki kullanıcı (opsiyonel)
	Category    Category
	Description string
	Anonymous   bool
	Contact     string // e-posta veya telefon (anonimse boş olabilir)
	Status      ApplicationStatus
	Score       int
	Priority    Priority
	SLAHours    int
	TriagedAt   *time.Time
	CreatedAt   time.Time
}

const (
	maxDescription = 5000
)

// FileApplication — yeni başvuru oluşturur (doğrulanmış).
func FileApplication(applicantID string, category Category, description, contact string, anonymous bool, now time.Time) (Application, error) {
	desc := strings.TrimSpace(description)
	if desc == "" {
		return Application{}, ErrEmptyDescription
	}
	if len(desc) > maxDescription {
		return Application{}, ErrDescriptionTooLong
	}
	if contact == "" && !anonymous {
		return Application{}, ErrEmptyDescription // iletişimsiz ve anonim değilse takip edilemez
	}
	return Application{
		ApplicantID: applicantID,
		Category:    category,
		Description: desc,
		Anonymous:   anonymous,
		Contact:     strings.TrimSpace(contact),
		Status:      AppNew,
		CreatedAt:   now.UTC(),
	}, nil
}

// TriageApplication — başvuruyu puanlar ve durumunu ilerletir.
func (a *Application) TriageApplication(in TriageInput, now time.Time) error {
	if a.Status != AppNew {
		return ErrAlreadyTriaged
	}
	if !a.Status.canGoTo(AppTriaged) {
		return ErrInvalidTransition
	}
	a.Score, a.Priority = Triage(in)
	a.SLAHours = a.Priority.SLAHours()
	t := now.UTC()
	a.TriagedAt = &t
	a.Status = AppTriaged
	return nil
}

// Reject — başvuruyu reddeder (triyaj öncesi veya sonrası).
func (a *Application) Reject() error {
	if !a.Status.canGoTo(AppRejected) {
		return ErrInvalidTransition
	}
	a.Status = AppRejected
	return nil
}

// MarkAssigned — triyaj edilmiş başvuru bir uzmana/vakaya bağlandı.
func (a *Application) MarkAssigned() error {
	if a.Status != AppTriaged {
		return ErrNotTriaged
	}
	if !a.Status.canGoTo(AppAssigned) {
		return ErrInvalidTransition
	}
	a.Status = AppAssigned
	return nil
}

// MarkConverted — başvuru vakaya dönüştü.
func (a *Application) MarkConverted() error {
	if !a.Status.canGoTo(AppConverted) {
		return ErrInvalidTransition
	}
	a.Status = AppConverted
	return nil
}

// --- Olaylar ---

// ApplicationFiled — yeni başvuru.
func ApplicationFiled(a Application) events.Event {
	return events.New("cases.ApplicationFiled", a.ID, map[string]string{
		"category":  string(a.Category),
		"anonymous": boolStr(a.Anonymous),
	})
}

// ApplicationTriagedEvent — triage tamamlandı.
func ApplicationTriagedEvent(a Application) events.Event {
	return events.New("cases.ApplicationTriaged", a.ID, map[string]string{
		"priority":  string(a.Priority),
		"score":     strconv.Itoa(a.Score),
		"sla_hours": strconv.Itoa(a.SLAHours),
	})
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
