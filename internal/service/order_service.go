package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"order-processing-system/internal/model"
	"order-processing-system/internal/repository"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxItemsPerOrder = 50

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type CreateItemInput struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
}
type CreateOrderInput struct {
	CustomerID string            `json:"customer_id"`
	Currency   string            `json:"currency"`
	Items      []CreateItemInput `json:"items"`
}
type OrderStore interface {
	Create(context.Context, *model.Order) error
	Get(context.Context, uuid.UUID) (*model.Order, error)
	List(context.Context, *model.OrderStatus, int, int) ([]model.Order, int64, error)
	Cancel(context.Context, uuid.UUID) (*model.Order, error)
	UpdateStatus(context.Context, uuid.UUID, model.OrderStatus) (*model.Order, error)
	ProcessPending(context.Context, time.Time) (int64, error)
}
type OrderService struct{ repo OrderStore }

func NewOrderService(repo OrderStore) *OrderService { return &OrderService{repo: repo} }
func (s *OrderService) Create(ctx context.Context, in CreateOrderInput) (*model.Order, error) {
	if strings.TrimSpace(in.CustomerID) == "" {
		return nil, errors.New("customer_id is required")
	}
	if !idPattern.MatchString(in.CustomerID) {
		return nil, errors.New("customer_id must contain only alphanumeric characters, hyphens, or underscores")
	}
	if len(in.Items) == 0 {
		return nil, errors.New("at least one order item is required")
	}
	if len(in.Items) > maxItemsPerOrder {
		return nil, fmt.Errorf("order cannot have more than %d items", maxItemsPerOrder)
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "USD"
	}
	if len(currency) != 3 {
		return nil, errors.New("currency must be a three-letter code")
	}
	order := &model.Order{CustomerID: strings.TrimSpace(in.CustomerID), Status: model.StatusPending, Currency: currency}
	for _, item := range in.Items {
		if strings.TrimSpace(item.ProductID) == "" {
			return nil, errors.New("product_id is required for every item")
		}
		if !idPattern.MatchString(item.ProductID) {
			return nil, errors.New("product_id must contain only alphanumeric characters, hyphens, or underscores")
		}
		if item.Quantity <= 0 {
			return nil, errors.New("item quantity must be greater than zero")
		}
		if item.UnitPrice <= 0 {
			return nil, errors.New("unit_price must be greater than zero")
		}
		if int64(item.Quantity) > 0 && item.UnitPrice > math.MaxInt64/int64(item.Quantity) {
			return nil, errors.New("item subtotal overflow")
		}
		subtotal := int64(item.Quantity) * item.UnitPrice
		if order.TotalAmount > math.MaxInt64-subtotal {
			return nil, errors.New("order total overflow")
		}
		order.TotalAmount += subtotal
		order.Items = append(order.Items, model.OrderItem{ProductID: strings.TrimSpace(item.ProductID), Quantity: item.Quantity, UnitPrice: item.UnitPrice, Subtotal: subtotal})
	}
	if err := s.repo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}
	return order, nil
}
func (s *OrderService) Get(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	return s.repo.Get(ctx, id)
}
func (s *OrderService) List(ctx context.Context, status *model.OrderStatus, limit, offset int) ([]model.Order, int64, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.List(ctx, status, limit, offset)
}
func (s *OrderService) Cancel(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	return s.repo.Cancel(ctx, id)
}
func (s *OrderService) UpdateStatus(ctx context.Context, id uuid.UUID, status model.OrderStatus) (*model.Order, error) {
	if !status.Valid() || status == model.StatusCancelled || status == model.StatusPending {
		return nil, errors.New("unsupported target status")
	}
	return s.repo.UpdateStatus(ctx, id, status)
}
func (s *OrderService) ProcessPending(ctx context.Context) (int64, error) {
	return s.repo.ProcessPending(ctx, time.Now().UTC())
}

var _ = repository.ErrNotFound
