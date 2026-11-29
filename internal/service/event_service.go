package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"kampustix/internal/model"
	"kampustix/internal/repository"
)

type EventService struct {
	Repo *repository.EventRepo
}

// Validasi data event sebelum disimpan.
func (s *EventService) ValidasiEvent(e *model.Event) error {
	if e == nil {
		return errors.New("data event tidak boleh kosong")
	}

	e.Title = strings.TrimSpace(e.Title)
	e.Venue = strings.TrimSpace(e.Venue)
	e.EventType = strings.ToUpper(strings.TrimSpace(e.EventType))
	e.Status = strings.ToUpper(strings.TrimSpace(e.Status))

	if e.Title == "" {
		return errors.New("judul event wajib diisi")
	}

	if e.Venue == "" {
		return errors.New("lokasi event wajib diisi")
	}

	if e.EventType != "CONCERT" && e.EventType != "SEMINAR" {
		return errors.New("jenis event harus CONCERT atau SEMINAR")
	}

	if e.Status == "" {
		e.Status = "UPCOMING"
	}

	if e.Status != "UPCOMING" &&
		e.Status != "ACTIVE" &&
		e.Status != "COMPLETED" &&
		e.Status != "CANCELLED" {
		return errors.New("status event tidak valid")
	}

	if e.TotalCapacity <= 0 {
		return errors.New("kapasitas event harus lebih dari 0")
	}

	if e.EventDate.IsZero() {
		return errors.New("tanggal event wajib diisi")
	}

	if e.CreatedBy <= 0 {
		return errors.New("ID pembuat event tidak valid")
	}

	return nil
}

// Mengambil seluruh event.
func (s *EventService) SemuaEvent(ctx context.Context) ([]model.Event, error) {
	return s.Repo.SemuaEvent(ctx)
}

// Mengambil event berdasarkan ID.
func (s *EventService) CariEventByID(ctx context.Context, id int64) (model.Event, error) {
	if id <= 0 {
		return model.Event{}, errors.New("ID event tidak valid")
	}

	return s.Repo.CariEventByID(ctx, id)
}

// Menambahkan event baru.
func (s *EventService) TambahEvent(ctx context.Context, e *model.Event) error {
	if err := s.ValidasiEvent(e); err != nil {
		return err
	}

	return s.Repo.TambahEvent(ctx, e)
}

// Memperbarui event.
func (s *EventService) UpdateEvent(ctx context.Context, e *model.Event) error {
	if e == nil || e.ID <= 0 {
		return errors.New("ID event tidak valid")
	}

	// Ambil data event lama.
	eventLama, err := s.CariEventByID(ctx, e.ID)
	if err != nil {
		return errors.New("event tidak ditemukan")
	}

	if strings.EqualFold(strings.TrimSpace(eventLama.Status), "CANCELLED") {
		return errors.New("event yang sudah dibatalkan tidak dapat diedit")
	}

	// Pembatalan event ditangani oleh Anggota 5.
	if strings.EqualFold(strings.TrimSpace(e.Status), "CANCELLED") {
		return errors.New("pembatalan event ditangani oleh sistem refund")
	}

	if err := s.ValidasiEvent(e); err != nil {
		return err
	}

	// Pastikan kapasitas baru tidak lebih kecil dari
	// total kuota seluruh kategori yang sudah dibuat.
	kategoriList, err := s.SemuaKategoriByEventID(ctx, e.ID)
	if err != nil {
		return errors.New("gagal mengambil data kategori event")
	}

	totalKuota := 0
	for _, kategori := range kategoriList {
		totalKuota += kategori.TotalQuota
	}

	if e.TotalCapacity < totalKuota {
		return errors.New("kapasitas event tidak boleh lebih kecil dari total kuota kategori")
	}

	// Pertahankan pembuat event dari data lama.
	e.CreatedBy = eventLama.CreatedBy

	return s.Repo.UpdateEvent(ctx, e)
}

// Menghapus event.
func (s *EventService) HapusEvent(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("ID event tidak valid")
	}

	return s.Repo.HapusEvent(ctx, id)
}

// Validasi kategori tiket sebelum disimpan.
func (s *EventService) ValidasiKategori(k *model.TicketCategory) error {
	if k == nil {
		return errors.New("data kategori tidak boleh kosong")
	}

	k.CategoryName = strings.TrimSpace(k.CategoryName)

	if k.EventID <= 0 {
		return errors.New("ID event tidak valid")
	}

	if k.CategoryName == "" {
		return errors.New("nama kategori wajib diisi")
	}

	if k.TotalQuota <= 0 {
		return errors.New("kuota kategori harus lebih dari 0")
	}

	return nil
}

// Mengambil seluruh kategori milik suatu event.
func (s *EventService) SemuaKategoriByEventID(
	ctx context.Context,
	eventID int64,
) ([]model.TicketCategory, error) {
	if eventID <= 0 {
		return nil, errors.New("ID event tidak valid")
	}

	return s.Repo.SemuaKategoriByEventID(ctx, eventID)
}

// Menambahkan kategori tiket baru.
func (s *EventService) TambahKategori(
	ctx context.Context,
	k *model.TicketCategory,
) error {
	// Validasi dasar kategori.
	if err := s.ValidasiKategori(k); err != nil {
		return err
	}

	// Pastikan event tersedia.
	event, err := s.CariEventByID(ctx, k.EventID)
	if err != nil {
		return errors.New("event tidak ditemukan")
	}

	// Ambil seluruh kategori milik event tersebut.
	kategoriList, err := s.SemuaKategoriByEventID(ctx, k.EventID)
	if err != nil {
		return errors.New("gagal mengambil data kategori")
	}

	// Hitung total kuota kategori yang sudah ada.
	totalKuota := k.TotalQuota

	for _, kategori := range kategoriList {
		totalKuota += kategori.TotalQuota
	}

	// Pastikan total kuota tidak melebihi kapasitas event.
	if totalKuota > event.TotalCapacity {
		return errors.New("total kuota kategori melebihi kapasitas event")
	}

	// Simpan kategori jika seluruh validasi berhasil.
	return s.Repo.TambahKategori(ctx, k)
}

// Validasi tier tiket sebelum disimpan.
func (s *EventService) ValidasiTier(t *model.TicketTier) error {
	if t == nil {
		return errors.New("data tier tidak boleh kosong")
	}

	t.TierName = strings.TrimSpace(t.TierName)

	if t.CategoryID <= 0 {
		return errors.New("ID kategori tidak valid")
	}

	if t.TierName == "" {
		return errors.New("nama tier wajib diisi")
	}

	if t.SequenceOrder <= 0 {
		return errors.New("urutan tier harus lebih dari 0")
	}

	if t.Price <= 0 || math.IsNaN(t.Price) || math.IsInf(t.Price, 0) {
		return errors.New("harga tier harus berupa angka valid dan lebih dari 0")
	}

	if t.Quota <= 0 {
		return errors.New("kuota tier harus lebih dari 0")
	}

	if t.StartDate.IsZero() || t.EndDate.IsZero() {
		return errors.New("tanggal mulai dan akhir tier wajib diisi")
	}

	if !t.StartDate.Before(t.EndDate) {
		return errors.New("tanggal mulai harus lebih awal dari tanggal akhir")
	}

	if t.UsedQuota < 0 || t.UsedQuota > t.Quota {
		return errors.New("jumlah tiket terpakai tidak valid")
	}

	return nil
}

// Mengambil seluruh tier milik suatu kategori.
func (s *EventService) SemuaTierByCategoryID(
	ctx context.Context,
	categoryID int64,
) ([]model.TicketTier, error) {
	if categoryID <= 0 {
		return nil, errors.New("ID kategori tidak valid")
	}

	return s.Repo.SemuaTierByCategoryID(ctx, categoryID)
}

// Menambahkan tier tiket baru.
func (s *EventService) TambahTier(
	ctx context.Context,
	t *model.TicketTier,
) error {
	// Validasi dasar tier.
	if err := s.ValidasiTier(t); err != nil {
		return err
	}

	// Ambil kategori berdasarkan ID.
	kategori, err := s.CariKategoriByID(ctx, t.CategoryID)
	if err != nil {
		return errors.New("kategori tiket tidak ditemukan")
	}

	// Ambil event pemilik kategori.
	event, err := s.CariEventByID(ctx, kategori.EventID)
	if err != nil {
		return errors.New("event tidak ditemukan")
	}

	// Pastikan tanggal akhir tier tidak melewati tanggal event.
	if t.EndDate.After(event.EventDate) {
		return errors.New("tanggal akhir tier tidak boleh melewati tanggal event")
	}

	// Ambil seluruh tier dalam kategori tersebut.
	tiers, err := s.SemuaTierByCategoryID(ctx, t.CategoryID)
	if err != nil {
		return errors.New("gagal mengambil data tier")
	}

	totalKuota := t.Quota

	for _, tier := range tiers {
		// Cegah urutan tier yang sama.
		if tier.SequenceOrder == t.SequenceOrder {
			return errors.New("urutan tier sudah digunakan")
		}

		totalKuota += tier.Quota
	}

	// Pastikan total kuota tier tidak melebihi kuota kategori.
	if totalKuota > kategori.TotalQuota {
		return errors.New("total kuota tier melebihi kuota kategori")
	}

	// Simpan tier jika seluruh validasi berhasil.
	return s.Repo.TambahTier(ctx, t)
}

// Memperbarui data tier tiket.
func (s *EventService) UpdateTier(
	ctx context.Context,
	t *model.TicketTier,
) error {
	if t == nil {
		return errors.New("data tier tidak boleh kosong")
	}

	if t.ID <= 0 {
		return errors.New("ID tier tidak valid")
	}

	// Ambil tier lama untuk mengetahui kategori dan kuota yang sudah terpakai.
	tiers, err := s.SemuaTierByCategoryID(ctx, t.CategoryID)
	if err != nil {
		return errors.New("gagal mengambil data tier")
	}

	var tierLama *model.TicketTier

	for i := range tiers {
		if tiers[i].ID == t.ID {
			tierLama = &tiers[i]
			break
		}
	}

	if tierLama == nil {
		return errors.New("tier tiket tidak ditemukan")
	}

	// Data yang tidak boleh diubah melalui form edit.
	t.CategoryID = tierLama.CategoryID
	t.TierName = tierLama.TierName
	t.SequenceOrder = tierLama.SequenceOrder
	t.UsedQuota = tierLama.UsedQuota

	// Validasi data menggunakan aturan tier yang sudah ada.
	if err := s.ValidasiTier(t); err != nil {
		return err
	}

	// Pastikan kategori dan event masih tersedia.
	kategori, err := s.CariKategoriByID(ctx, t.CategoryID)
	if err != nil {
		return errors.New("kategori tiket tidak ditemukan")
	}

	event, err := s.CariEventByID(ctx, kategori.EventID)
	if err != nil {
		return errors.New("event tidak ditemukan")
	}

	if t.EndDate.After(event.EventDate) {
		return errors.New("tanggal akhir tier tidak boleh melewati tanggal event")
	}

	// Pastikan total kuota seluruh tier tidak melebihi kuota kategori.
	totalKuota := 0

	for _, tier := range tiers {
		if tier.ID == t.ID {
			totalKuota += t.Quota
		} else {
			totalKuota += tier.Quota
		}
	}

	if totalKuota > kategori.TotalQuota {
		return errors.New("total kuota tier melebihi kuota kategori")
	}

	return s.Repo.UpdateTier(ctx, t)
}

// Mengambil tier aktif berdasarkan kategori.
func (s *EventService) CariTierAktif(
	ctx context.Context,
	categoryID int64,
) (*model.TicketTier, error) {
	if categoryID <= 0 {
		return nil, errors.New("ID kategori tidak valid")
	}

	return s.Repo.TierAktifByCategoryID(ctx, categoryID)
}

// Menghitung sisa kuota tiket.
func SisaKuota(totalQuota, usedQuota int) int {
	sisa := totalQuota - usedQuota

	if sisa < 0 {
		return 0
	}

	return sisa
}

// Menentukan tier tiket yang masih aktif berdasarkan aturan PRD.

// Menentukan tier tiket yang masih aktif berdasarkan aturan PRD.

func TierAktif(tiers []model.TicketTier, sekarang time.Time) *model.TicketTier {
	var tierTerpilih *model.TicketTier

	for i := range tiers {
		tier := &tiers[i]

		// Lewati tier yang kuotanya sudah habis.
		if tier.UsedQuota >= tier.Quota {
			continue
		}

		// Lewati tier yang masa penjualannya sudah berakhir.
		if sekarang.After(tier.EndDate) {
			continue
		}

		// Pilih tier dengan urutan terkecil.
		// StartDate sengaja tidak dijadikan syarat,
		// agar tier berikutnya dapat aktif ketika tier
		// sebelumnya habis sebelum tanggal mulai berikutnya.
		if tierTerpilih == nil ||
			tier.SequenceOrder < tierTerpilih.SequenceOrder {
			tierTerpilih = tier
		}
	}

	return tierTerpilih
}

func (s *EventService) CariKategoriByID(
	ctx context.Context,
	id int64,
) (model.TicketCategory, error) {
	if id <= 0 {
		return model.TicketCategory{}, errors.New("ID kategori tidak valid")
	}

	return s.Repo.CariKategoriByID(ctx, id)
}
