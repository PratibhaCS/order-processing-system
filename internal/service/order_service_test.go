package service

import (
	"context"
	"errors"
	"order-processing-system/internal/model"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeStore struct {
	created       *model.Order
	getResult     *model.Order
	getErr        error
	listResult    []model.Order
	listTotal     int64
	listErr       error
	cancelResult  *model.Order
	cancelErr     error
	updateResult  *model.Order
	updateErr     error
	processCount  int64
	processErr    error
}

func (f *fakeStore) Create(_ context.Context, o *model.Order) error { f.created = o; return nil }
func (f *fakeStore) Get(_ context.Context, _ uuid.UUID) (*model.Order, error) {
	return f.getResult, f.getErr
}
func (f *fakeStore) List(_ context.Context, _ *model.OrderStatus, _, _ int) ([]model.Order, int64, error) {
	return f.listResult, f.listTotal, f.listErr
}
func (f *fakeStore) Cancel(_ context.Context, _ uuid.UUID) (*model.Order, error) {
	return f.cancelResult, f.cancelErr
}
func (f *fakeStore) UpdateStatus(_ context.Context, _ uuid.UUID, _ model.OrderStatus) (*model.Order, error) {
	return f.updateResult, f.updateErr
}
func (f *fakeStore) ProcessPending(_ context.Context, _ time.Time) (int64, error) {
	return f.processCount, f.processErr
}
func TestCreateCalculatesTotalAndStartsPending(t *testing.T) {
	store := &fakeStore{}
	svc := NewOrderService(store)
	o, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "customer-1", Currency: "inr", Items: []CreateItemInput{{ProductID: "p1", Quantity: 2, UnitPrice: 1250}, {ProductID: "p2", Quantity: 1, UnitPrice: 500}}})
	require.NoError(t, err)
	require.Equal(t, model.StatusPending, o.Status)
	require.Equal(t, "INR", o.Currency)
	require.Equal(t, int64(3000), o.TotalAmount)
	require.Len(t, o.Items, 2)
}
func TestCreateRejectsEmptyItems(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1"})
	require.Error(t, err)
	require.EqualError(t, err, "at least one order item is required")
}
func TestCreateRejectsInvalidQuantity(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Items: []CreateItemInput{{ProductID: "p1", Quantity: 0, UnitPrice: 100}}})
	require.Error(t, err)
}
func TestCreateRejectsMissingCustomer(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{Items: []CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 100}}})
	require.Error(t, err)
}

func TestCreateRejectsInvalidCustomerIDFormat(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "customer 1!", Items: []CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 100}}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "customer_id must contain only alphanumeric")
}

func TestCreateRejectsInvalidProductIDFormat(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Items: []CreateItemInput{{ProductID: "p 1!", Quantity: 1, UnitPrice: 100}}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "product_id must contain only alphanumeric")
}

func TestCreateRejectsZeroUnitPrice(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Items: []CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 0}}})
	require.Error(t, err)
	require.EqualError(t, err, "unit_price must be greater than zero")
}

func TestCreateRejectsTooManyItems(t *testing.T) {
	items := make([]CreateItemInput, 51)
	for i := range items {
		items[i] = CreateItemInput{ProductID: "p1", Quantity: 1, UnitPrice: 100}
	}
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Items: items})
	require.Error(t, err)
	require.Contains(t, err.Error(), "more than 50 items")
}

func TestCreateDefaultsToUSD(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	o, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Items: []CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 100}}})
	require.NoError(t, err)
	require.Equal(t, "USD", o.Currency)
}

func TestCreateRejectsInvalidCurrency(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.Create(context.Background(), CreateOrderInput{CustomerID: "c1", Currency: "US", Items: []CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 100}}})
	require.Error(t, err)
}

func TestGetReturnsOrder(t *testing.T) {
	id := uuid.New()
	order := &model.Order{ID: id, CustomerID: "c1", Status: model.StatusPending}
	svc := NewOrderService(&fakeStore{getResult: order})
	got, err := svc.Get(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, id, got.ID)
}

func TestGetPropagatesError(t *testing.T) {
	svc := NewOrderService(&fakeStore{getErr: errors.New("not found")})
	_, err := svc.Get(context.Background(), uuid.New())
	require.Error(t, err)
}

func TestListReturnsOrders(t *testing.T) {
	orders := []model.Order{{CustomerID: "c1"}, {CustomerID: "c2"}}
	svc := NewOrderService(&fakeStore{listResult: orders, listTotal: 2})
	got, total, err := svc.List(context.Background(), nil, 10, 0)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, got, 2)
}

func TestListClampsInvalidLimit(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	// limit=0 should be clamped to 20
	_, _, err := svc.List(context.Background(), nil, 0, 0)
	require.NoError(t, err)
}

func TestListClampsNegativeOffset(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, _, err := svc.List(context.Background(), nil, 10, -5)
	require.NoError(t, err)
}

func TestCancelReturnsOrder(t *testing.T) {
	order := &model.Order{ID: uuid.New(), Status: model.StatusCancelled}
	svc := NewOrderService(&fakeStore{cancelResult: order})
	got, err := svc.Cancel(context.Background(), order.ID)
	require.NoError(t, err)
	require.Equal(t, model.StatusCancelled, got.Status)
}

func TestCancelPropagatesError(t *testing.T) {
	svc := NewOrderService(&fakeStore{cancelErr: errors.New("only PENDING orders can be cancelled")})
	_, err := svc.Cancel(context.Background(), uuid.New())
	require.Error(t, err)
}

func TestUpdateStatusAcceptsValidTransition(t *testing.T) {
	order := &model.Order{ID: uuid.New(), Status: model.StatusProcessing}
	svc := NewOrderService(&fakeStore{updateResult: order})
	got, err := svc.UpdateStatus(context.Background(), order.ID, model.StatusProcessing)
	require.NoError(t, err)
	require.Equal(t, model.StatusProcessing, got.Status)
}

func TestUpdateStatusRejectsCancelled(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.UpdateStatus(context.Background(), uuid.New(), model.StatusCancelled)
	require.Error(t, err)
	require.EqualError(t, err, "unsupported target status")
}

func TestUpdateStatusRejectsPending(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.UpdateStatus(context.Background(), uuid.New(), model.StatusPending)
	require.Error(t, err)
	require.EqualError(t, err, "unsupported target status")
}

func TestUpdateStatusRejectsInvalidStatus(t *testing.T) {
	svc := NewOrderService(&fakeStore{})
	_, err := svc.UpdateStatus(context.Background(), uuid.New(), model.OrderStatus("INVALID"))
	require.Error(t, err)
}

func TestProcessPendingReturnsCount(t *testing.T) {
	svc := NewOrderService(&fakeStore{processCount: 3})
	count, err := svc.ProcessPending(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestProcessPendingPropagatesError(t *testing.T) {
	svc := NewOrderService(&fakeStore{processErr: errors.New("db error")})
	_, err := svc.ProcessPending(context.Background())
	require.Error(t, err)
}
