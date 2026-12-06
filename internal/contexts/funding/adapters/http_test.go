package adapters_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	fundadapters "github.com/cryptrx/bit/internal/contexts/funding/adapters"
	fundapp "github.com/cryptrx/bit/internal/contexts/funding/application"
	funddom "github.com/cryptrx/bit/internal/contexts/funding/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

type memCamps struct {
	byID, bySlug map[string]funddom.Campaign
	next         int
}

func newCamps() *memCamps {
	return &memCamps{byID: map[string]funddom.Campaign{}, bySlug: map[string]funddom.Campaign{}, next: 1}
}

func (r *memCamps) Create(_ context.Context, c funddom.Campaign) (string, error) {
	id := "camp-" + string(rune('0'+r.next))
	r.next++
	c.ID = id
	r.byID[id] = c
	r.bySlug[c.Slug] = c
	return id, nil
}

func (r *memCamps) Get(_ context.Context, id string) (funddom.Campaign, error) {
	c, ok := r.byID[id]
	if !ok {
		return funddom.Campaign{}, errors.New("yok")
	}
	return c, nil
}

func (r *memCamps) GetBySlug(_ context.Context, slug string) (funddom.Campaign, error) {
	c, ok := r.bySlug[slug]
	if !ok {
		return funddom.Campaign{}, errors.New("yok")
	}
	return c, nil
}

func (r *memCamps) Update(_ context.Context, c funddom.Campaign) error {
	r.byID[c.ID] = c
	r.bySlug[c.Slug] = c
	return nil
}

func (r *memCamps) ListActive(context.Context, int) ([]funddom.Campaign, error) {
	var out []funddom.Campaign
	for _, c := range r.byID {
		if c.State == funddom.CampaignActive {
			out = append(out, c)
		}
	}
	return out, nil
}

type memDons struct {
	byID map[string]funddom.Donation
	refs map[string]bool
	next int
}

func newDons() *memDons {
	return &memDons{byID: map[string]funddom.Donation{}, refs: map[string]bool{}, next: 1}
}

func (r *memDons) Create(_ context.Context, d funddom.Donation) (string, error) {
	id := "don-" + string(rune('0'+r.next))
	r.next++
	d.ID = id
	r.byID[id] = d
	if d.ProviderRef != "" {
		r.refs[d.ProviderRef] = true
	}
	return id, nil
}

func (r *memDons) Get(_ context.Context, id string) (funddom.Donation, error) {
	d, ok := r.byID[id]
	if !ok {
		return funddom.Donation{}, errors.New("yok")
	}
	return d, nil
}

func (r *memDons) Update(_ context.Context, d funddom.Donation) error {
	r.byID[d.ID] = d
	return nil
}

func (r *memDons) ExistsByProviderRef(_ context.Context, ref string) (bool, error) {
	return r.refs[ref], nil
}

type memEv struct{}

func (memEv) Publish(context.Context, ...events.Event) error { return nil }

type tx struct {
	c  fundapp.CampaignRepository
	d  fundapp.DonationRepository
	ev fundapp.EventPublisher
}

func (x tx) Campaigns() fundapp.CampaignRepository { return x.c }
func (x tx) Donations() fundapp.DonationRepository { return x.d }
func (x tx) Events() fundapp.EventPublisher        { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, fundapp.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

func newHandler() *fundadapters.Handler {
	c, d := newCamps(), newDons()
	u := uow{t: tx{c: c, d: d, ev: memEv{}}}
	return fundadapters.NewHandler(
		fundapp.NewCreateCampaign(u, clock{}),
		fundapp.NewDonate(u, clock{}),
		fundapp.NewRefundDonation(u, clock{}),
		c,
	)
}

func postForm(t *testing.T, form url.Values) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestCreateCampaign_HTTP(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.CreateCampaign(rec, postForm(t, url.Values{
		"slug": {"afet"}, "title": {"Afet"}, "goal_minor": {"100000"}, "activate": {"1"},
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("kod: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"state":"active"`) {
		t.Fatalf("gövde: %s", body)
	}

	// hedef 0 → 400
	rec2 := httptest.NewRecorder()
	h.CreateCampaign(rec2, postForm(t, url.Values{"slug": {"x"}, "title": {"y"}, "goal_minor": {"0"}}))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("hedef 0: %d", rec2.Code)
	}
	// sayı olmayan hedef → 400
	rec3 := httptest.NewRecorder()
	h.CreateCampaign(rec3, postForm(t, url.Values{"slug": {"x"}, "title": {"y"}, "goal_minor": {"abc"}}))
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("sayı değil: %d", rec3.Code)
	}
}

func TestDonate_HTTPAndIdempotency(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.CreateCampaign(rec, postForm(t, url.Values{
		"slug": {"k"}, "title": {"K"}, "goal_minor": {"10000"}, "activate": {"1"},
	}))

	donReq := postForm(t, url.Values{"amount_minor": {"5000"}, "currency": {"TRY"}, "provider_ref": {"p1"}})
	donReq.SetPathValue("slug", "k")
	rec2 := httptest.NewRecorder()
	h.Donate(rec2, donReq)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("bağış: %d %s", rec2.Code, rec2.Body.String())
	}

	// aynı ref → 409
	donReq2 := postForm(t, url.Values{"amount_minor": {"1000"}, "provider_ref": {"p1"}})
	donReq2.SetPathValue("slug", "k")
	rec3 := httptest.NewRecorder()
	h.Donate(rec3, donReq2)
	if rec3.Code != http.StatusConflict {
		t.Fatalf("idempotency: %d", rec3.Code)
	}

	// pasif kampanya → 409
	rec4 := httptest.NewRecorder()
	h.CreateCampaign(rec4, postForm(t, url.Values{"slug": {"taslak"}, "title": {"T"}, "goal_minor": {"1000"}}))
	donReq3 := postForm(t, url.Values{"amount_minor": {"1000"}, "provider_ref": {"p2"}})
	donReq3.SetPathValue("slug", "taslak")
	rec5 := httptest.NewRecorder()
	h.Donate(rec5, donReq3)
	if rec5.Code != http.StatusConflict {
		t.Fatalf("pasif: %d", rec5.Code)
	}
}

func TestRefund_HTTP(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.CreateCampaign(rec, postForm(t, url.Values{"slug": {"r"}, "title": {"R"}, "goal_minor": {"10000"}, "activate": {"1"}}))

	donReq := postForm(t, url.Values{"amount_minor": {"5000"}, "provider_ref": {"rp1"}})
	donReq.SetPathValue("slug", "r")
	donRec := httptest.NewRecorder()
	h.Donate(donRec, donReq)
	// id'yi gövdeden çek
	body := donRec.Body.String()
	idStart := strings.Index(body, `"id":"`) + 6
	idEnd := strings.Index(body[idStart:], `"`) + idStart
	donationID := body[idStart:idEnd]

	refReq := postForm(t, url.Values{"amount_minor": {"2000"}})
	refReq.SetPathValue("id", donationID)
	refRec := httptest.NewRecorder()
	h.Refund(refRec, refReq)
	if refRec.Code != http.StatusOK {
		t.Fatalf("iade: %d %s", refRec.Code, refRec.Body.String())
	}

	// aşan iade → 409
	overReq := postForm(t, url.Values{"amount_minor": {"9000"}})
	overReq.SetPathValue("id", donationID)
	overRec := httptest.NewRecorder()
	h.Refund(overRec, overReq)
	if overRec.Code != http.StatusConflict {
		t.Fatalf("aşan: %d", overRec.Code)
	}
}

func TestListCampaigns_HTTP(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.CreateCampaign(rec, postForm(t, url.Values{"slug": {"l1"}, "title": {"L1"}, "goal_minor": {"1000"}, "activate": {"1"}}))

	rec2 := httptest.NewRecorder()
	h.ListCampaigns(rec2, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if rec2.Code != http.StatusOK {
		t.Fatalf("liste: %d", rec2.Code)
	}
	if !strings.Contains(rec2.Body.String(), `"count":1`) {
		t.Fatalf("liste gövde: %s", rec2.Body.String())
	}
}
