package repository

import (
	"context"
	"errors"
	"order-processing-system/internal/model"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNotFound = errors.New("order not found")

type OrderRepository struct{ db *gorm.DB }

func NewOrderRepository(db *gorm.DB) *OrderRepository { return &OrderRepository{db: db} }

func (r *OrderRepository) Create(ctx context.Context, order *model.Order) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(order).Error; err != nil {
			return err
		}
		return nil
	})
}
func (r *OrderRepository) Get(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	var order model.Order
	err := r.db.WithContext(ctx).Preload("Items").First(&order, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &order, nil
}
func (r *OrderRepository) List(ctx context.Context, status *model.OrderStatus, limit, offset int) ([]model.Order, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Order{})
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var orders []model.Order
	err := query.Preload("Items").Order("created_at DESC").Limit(limit).Offset(offset).Find(&orders).Error
	return orders, total, err
}
func (r *OrderRepository) Cancel(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	var order model.Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if order.Status != model.StatusPending {
			return errors.New("only PENDING orders can be cancelled")
		}
		if err := tx.Model(&order).Update("status", model.StatusCancelled).Error; err != nil {
			return err
		}
		order.Status = model.StatusCancelled
		return tx.Preload("Items").First(&order, "id = ?", id).Error
	})
	return &order, err
}
func (r *OrderRepository) UpdateStatus(ctx context.Context, id uuid.UUID, next model.OrderStatus) (*model.Order, error) {
	var order model.Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !validTransition(order.Status, next) {
			return errors.New("invalid status transition")
		}
		if err := tx.Model(&order).Update("status", next).Error; err != nil {
			return err
		}
		order.Status = next
		return tx.Preload("Items").First(&order, "id = ?", id).Error
	})
	return &order, err
}
func validTransition(from, to model.OrderStatus) bool {
	switch from {
	case model.StatusPending:
		return to == model.StatusProcessing || to == model.StatusCancelled
	case model.StatusProcessing:
		return to == model.StatusShipped
	case model.StatusShipped:
		return to == model.StatusDelivered
	}
	return false
}

const pendingBatchSize = 100

// ProcessPending atomically claims and updates pending orders in batches of 100.
// SKIP LOCKED allows multiple worker instances to run without contending on the same rows.
func (r *OrderRepository) ProcessPending(ctx context.Context, now time.Time) (int64, error) {
	var total int64
	for {
		count, err := r.processBatch(ctx, now)
		if err != nil {
			return total, err
		}
		total += count
		if count < pendingBatchSize {
			return total, nil
		}
	}
}

func (r *OrderRepository) processBatch(ctx context.Context, now time.Time) (int64, error) {
	var updated int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var orders []model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", model.StatusPending).
			Limit(pendingBatchSize).
			Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) == 0 {
			return nil
		}
		ids := make([]uuid.UUID, 0, len(orders))
		for _, o := range orders {
			ids = append(ids, o.ID)
		}
		result := tx.Model(&model.Order{}).Where("id IN ? AND status = ?", ids, model.StatusPending).Updates(map[string]any{"status": model.StatusProcessing, "updated_at": now})
		updated = result.RowsAffected
		return result.Error
	})
	return updated, err
}
