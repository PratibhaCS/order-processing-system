package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"order-processing-system/internal/model"
	"order-processing-system/internal/repository"
	"order-processing-system/internal/service"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func init() { gin.SetMode(gin.TestMode) }

type fakeService struct {
	createResult *model.Order
	createErr    error
	getResult    *model.Order
	getErr       error
	listResult   []model.Order
	listTotal    int64
	listErr      error
	cancelResult *model.Order
	cancelErr    error
	updateResult *model.Order
	updateErr    error
}

func (f *fakeService) Create(_ context.Context, _ service.CreateOrderInput) (*model.Order, error) {
	return f.createResult, f.createErr
}
func (f *fakeService) Get(_ context.Context, _ uuid.UUID) (*model.Order, error) {
	return f.getResult, f.getErr
}
func (f *fakeService) List(_ context.Context, _ *model.OrderStatus, _, _ int) ([]model.Order, int64, error) {
	return f.listResult, f.listTotal, f.listErr
}
func (f *fakeService) Cancel(_ context.Context, _ uuid.UUID) (*model.Order, error) {
	return f.cancelResult, f.cancelErr
}
func (f *fakeService) UpdateStatus(_ context.Context, _ uuid.UUID, _ model.OrderStatus) (*model.Order, error) {
	return f.updateResult, f.updateErr
}

func setupRouter(svc orderService) *gin.Engine {
	r := gin.New()
	h := &OrderHandler{service: svc}
	h.Register(r)
	return r
}

func TestCreateOrderReturns201(t *testing.T) {
	order := &model.Order{ID: uuid.New(), CustomerID: "c1", Status: model.StatusPending, TotalAmount: 1000, Currency: "USD"}
	r := setupRouter(&fakeService{createResult: order})
	body, _ := json.Marshal(service.CreateOrderInput{
		CustomerID: "c1", Currency: "USD",
		Items: []service.CreateItemInput{{ProductID: "p1", Quantity: 1, UnitPrice: 1000}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestCreateOrderReturns400OnBadBody(t *testing.T) {
	r := setupRouter(&fakeService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateOrderReturns400OnServiceError(t *testing.T) {
	r := setupRouter(&fakeService{createErr: errors.New("at least one order item is required")})
	body, _ := json.Marshal(service.CreateOrderInput{CustomerID: "c1"})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetOrderReturns200(t *testing.T) {
	id := uuid.New()
	order := &model.Order{ID: id, CustomerID: "c1", Status: model.StatusPending}
	r := setupRouter(&fakeService{getResult: order})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/"+id.String(), nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestGetOrderReturns404WhenNotFound(t *testing.T) {
	r := setupRouter(&fakeService{getErr: repository.ErrNotFound})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/"+uuid.New().String(), nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetOrderReturns400OnInvalidID(t *testing.T) {
	r := setupRouter(&fakeService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/not-a-uuid", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestListOrdersReturns200(t *testing.T) {
	orders := []model.Order{{CustomerID: "c1"}, {CustomerID: "c2"}}
	r := setupRouter(&fakeService{listResult: orders, listTotal: 2})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestListOrdersFiltersByStatus(t *testing.T) {
	r := setupRouter(&fakeService{listResult: []model.Order{}, listTotal: 0})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders?status=pending", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestListOrdersReturns400OnInvalidStatus(t *testing.T) {
	r := setupRouter(&fakeService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders?status=BOGUS", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCancelOrderReturns200(t *testing.T) {
	id := uuid.New()
	order := &model.Order{ID: id, Status: model.StatusCancelled}
	r := setupRouter(&fakeService{cancelResult: order})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+id.String()+"/cancel", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCancelOrderReturns409WhenNotPending(t *testing.T) {
	r := setupRouter(&fakeService{cancelErr: errors.New("only PENDING orders can be cancelled")})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+uuid.New().String()+"/cancel", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)
}

func TestUpdateStatusReturns200(t *testing.T) {
	id := uuid.New()
	order := &model.Order{ID: id, Status: model.StatusProcessing}
	r := setupRouter(&fakeService{updateResult: order})
	body, _ := json.Marshal(map[string]string{"status": "PROCESSING"})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+id.String()+"/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestUpdateStatusReturns400OnBadBody(t *testing.T) {
	r := setupRouter(&fakeService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+uuid.New().String()+"/status", bytes.NewReader([]byte("bad")))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateStatusReturns409OnInvalidTransition(t *testing.T) {
	r := setupRouter(&fakeService{updateErr: errors.New("invalid status transition")})
	body, _ := json.Marshal(map[string]string{"status": "SHIPPED"})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+uuid.New().String()+"/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)
}
