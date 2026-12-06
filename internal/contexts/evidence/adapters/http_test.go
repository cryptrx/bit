package adapters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	evadapters "github.com/cryptrx/bit/internal/contexts/evidence/adapters"
	evapp "github.com/cryptrx/bit/internal/contexts/evidence/application"
	evdom "github.com/cryptrx/bit/internal/contexts/evidence/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// --- fakes ---

type memRepo struct {
	items   map[string]evdom.EvidenceItem
	custody map[string][]evdom.CustodyEntry
	nextID  int
}

func newMemRepo() *memRepo {
	return &memRepo{items: map[string]evdom.EvidenceItem{}, custody: map[string][]evdom.CustodyEntry{}, nextID: 1}
}

func (r *memRepo) Create(_ context.Context, e evdom.EvidenceItem) (string, error) {
	id := "ev-" + string(rune('0'+r.nextID))
	r.nextID++
	e.ID = id
	r.items[id] = e
	return id, nil
}

func (r *memRepo) Get(_ context.Context, id string) (evdom.EvidenceItem, error) {
	e, ok := r.items[id]
	if !ok {
		return evdom.EvidenceItem{}, evdom.ErrNotSealed
	}
	return e, nil
}

func (r *memRepo) Update(_ context.Context, e evdom.EvidenceItem) error {
	r.items[e.ID] = e
	return nil
}

func (r *memRepo) ListByCase(_ context.Context, caseID string) ([]evdom.EvidenceItem, error) {
	var out []evdom.EvidenceItem
	for _, e := range r.items {
		if e.CaseID == caseID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *memRepo) AddCustody(_ context.Context, c evdom.CustodyEntry) error {
	r.custody[c.EvidenceID] = append(r.custody[c.EvidenceID], c)
	return nil
}

func (r *memRepo) ListCustody(_ context.Context, id string) ([]evdom.CustodyEntry, error) {
	return r.custody[id], nil
}

type memEv struct{}

func (memEv) Publish(context.Context, ...events.Event) error { return nil }

type tx struct {
	r  evapp.EvidenceRepository
	ev evapp.EventPublisher
}

func (x tx) Evidence() evapp.EvidenceRepository { return x.r }
func (x tx) Events() evapp.EventPublisher       { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, evapp.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

const (
	tDigest = "8fc44e1a9ca3ce9159d59c5c41a6e4ca77ef58f15fa274905cce8e1c5242b0cf"
	tSHA    = "136a276561a8d257afa8edb57b3bb210e6b7e5c1a8a8e0a7c0bb9a6e1d0a1b2c"
	tSig    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tPub    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type okSealer struct {
	valid bool
	fail  bool
}

func (s okSealer) Seal(context.Context, []byte) (digest, sha, sig, pub string, err error) {
	if s.fail {
		return "", "", "", "", evdom.ErrInvalidSeal
	}
	return tDigest, tSHA, tSig, tPub, nil
}

func (s okSealer) Verify(context.Context, string, string, string) (bool, error) {
	return s.valid, nil
}

func newHandler() (*evadapters.EvidenceHandler, *memRepo) {
	r := newMemRepo()
	u := uow{t: tx{r: r, ev: memEv{}}}
	h := evadapters.NewEvidenceHandler(
		evapp.NewUploadEvidence(u, clock{}),
		evapp.NewSealEvidence(u, okSealer{valid: true}, clock{}),
		evapp.NewVerifyEvidence(u, okSealer{valid: true}, clock{}),
		r,
	)
	return h, r
}

// multipart isteği üretir.
func multipartReq(t *testing.T, path string, fields map[string]string, fileField, filename, contentType string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if fileField != "" {
		part, err := w.CreatePart(map[string][]string{
			"Content-Disposition": {`form-data; name="` + fileField + `"; filename="` + filename + `"`},
			"Content-Type":        {contentType},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("json: %v (%s)", err, body)
	}
	return m
}

// --- testler ---

func TestUpload_OK(t *testing.T) {
	t.Parallel()
	h, repo := newHandler()
	rec := httptest.NewRecorder()
	h.Upload(rec, multipartReq(t, "/api/evidence",
		map[string]string{"case_id": "", "uploaded_by": "u1"},
		"file", "delil.txt", "text/plain", []byte("içerik")))

	if rec.Code != http.StatusCreated {
		t.Fatalf("kod: %d %s", rec.Code, rec.Body.String())
	}
	got := decode(t, rec.Body.Bytes())
	if got["state"] != "uploaded" {
		t.Fatalf("state: %v", got)
	}
	if len(repo.custody[got["id"].(string)]) != 1 {
		t.Fatal("zincir kaydı yok")
	}
}

func TestUpload_Errors(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()

	// file alanı yok → 400
	rec := httptest.NewRecorder()
	h.Upload(rec, multipartReq(t, "/api/evidence", map[string]string{"uploaded_by": "u1"}, "", "", "", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("file yok: %d", rec.Code)
	}

	// desteklenmeyen tür → 400
	rec2 := httptest.NewRecorder()
	h.Upload(rec2, multipartReq(t, "/api/evidence", map[string]string{"uploaded_by": "u1"},
		"file", "x.exe", "application/x-msdownload", []byte("MZ")))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("tür: %d", rec2.Code)
	}

	// boş içerik → 400
	rec3 := httptest.NewRecorder()
	h.Upload(rec3, multipartReq(t, "/api/evidence", map[string]string{"uploaded_by": "u1"},
		"file", "x.txt", "text/plain", []byte("")))
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("boş: %d", rec3.Code)
	}
}

func TestSeal_OK(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()

	upRec := httptest.NewRecorder()
	h.Upload(upRec, multipartReq(t, "/", map[string]string{"uploaded_by": "u1"},
		"file", "d.txt", "text/plain", []byte("x")))
	id := decode(t, upRec.Body.Bytes())["id"].(string)

	sealReq := multipartReq(t, "/", map[string]string{"actor_id": "u1"}, "file", "d.txt", "text/plain", []byte("x"))
	sealReq.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	h.Seal(rec, sealReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("mühür: %d %s", rec.Code, rec.Body.String())
	}
	got := decode(t, rec.Body.Bytes())
	if got["state"] != "sealed" || got["digest"] != tDigest {
		t.Fatalf("mühür: %v", got)
	}
}

func TestSeal_AlreadySealed(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	upRec := httptest.NewRecorder()
	h.Upload(upRec, multipartReq(t, "/", map[string]string{"uploaded_by": "u1"},
		"file", "d.txt", "text/plain", []byte("x")))
	id := decode(t, upRec.Body.Bytes())["id"].(string)

	for i := 0; i < 2; i++ {
		req := multipartReq(t, "/", map[string]string{"actor_id": "u1"}, "file", "d.txt", "text/plain", []byte("x"))
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		h.Seal(rec, req)
		if i == 0 && rec.Code != http.StatusOK {
			t.Fatalf("ilk mühür: %d", rec.Code)
		}
		if i == 1 && rec.Code != http.StatusConflict {
			t.Fatalf("ikinci mühür 409 olmalı: %d", rec.Code)
		}
	}
}

func TestVerify_OK(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	upRec := httptest.NewRecorder()
	h.Upload(upRec, multipartReq(t, "/", map[string]string{"uploaded_by": "u1"},
		"file", "d.txt", "text/plain", []byte("x")))
	id := decode(t, upRec.Body.Bytes())["id"].(string)

	sealReq := multipartReq(t, "/", map[string]string{"actor_id": "u1"}, "file", "d.txt", "text/plain", []byte("x"))
	sealReq.SetPathValue("id", id)
	sealRec := httptest.NewRecorder()
	h.Seal(sealRec, sealReq)
	if sealRec.Code != http.StatusOK {
		t.Fatalf("mühür: %d", sealRec.Code)
	}

	body := url.Values{"actor_id": {"u1"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	h.Verify(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("doğrulama: %d %s", rec.Code, rec.Body.String())
	}
	got := decode(t, rec.Body.Bytes())
	if got["valid"] != true || got["chain_intact"] != true {
		t.Fatalf("doğrulama sonucu: %v", got)
	}
}

func TestVerify_NotSealed(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	upRec := httptest.NewRecorder()
	h.Upload(upRec, multipartReq(t, "/", map[string]string{"uploaded_by": "u1"},
		"file", "d.txt", "text/plain", []byte("x")))
	id := decode(t, upRec.Body.Bytes())["id"].(string)

	body := url.Values{"actor_id": {"u1"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	h.Verify(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("mühürsüz doğrulama 409 olmalı: %d", rec.Code)
	}
}
